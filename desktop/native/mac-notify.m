// bunki's native part for macOS: whether macOS shows bunki's notifications,
// and the request for the permission. Two functions, read(fn) and ask(fn).
// Each returns at once and calls fn once with one word when macOS answers,
// which may be much later or never:
//
//   read: "not_asked", "refused", "allowed" or "unknown"
//   ask:  "allowed" or "refused"
//
// macOS answers on a thread of its own, so the word goes to JavaScript through
// a thread-safe function. That doesn't keep the app running, and an answer
// that comes after the app has let go of it is dropped (BunkiCall).
//
// Built by scripts/build-native.sh. With BUNKI_STAND_IN defined it never talks
// to macOS: test/macnotify.test.mjs uses that to answer late or not at all.
#include <node_api.h>
#include <stdlib.h>
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>

// One call from JavaScript that waits for its answer. The lock is held while
// the word is handed over and while Node lets go of the function, so neither
// happens during the other.
@interface BunkiCall : NSObject {
  @public
  napi_threadsafe_function _fn;
}
- (void)answer:(const char *)word;
- (void)letGo;
@end

@implementation BunkiCall
- (void)answer:(const char *)word {
  @synchronized(self) {
    if (_fn != NULL) {
      // One that answers napi_closing is Node's to let go of, not ours.
      if (napi_call_threadsafe_function(_fn, (void *)word, napi_tsfn_nonblocking) != napi_closing) {
        napi_release_threadsafe_function(_fn, napi_tsfn_release);
      }
      _fn = NULL;
    }
  }
}
- (void)letGo {
  @synchronized(self) {
    _fn = NULL;
  }
}
@end

// Runs on JavaScript's thread. env is NULL when Node is shutting down.
static void CallBack(napi_env env, napi_value fn, void *context, void *word) {
  if (env == NULL || fn == NULL) {
    return;
  }
  napi_value undefined, arg;
  if (napi_get_undefined(env, &undefined) == napi_ok && napi_create_string_utf8(env, word, NAPI_AUTO_LENGTH, &arg) == napi_ok) {
    napi_call_function(env, undefined, fn, 1, &arg, NULL);
  }
}

static void Finalize(napi_env env, void *data, void *context) {
  BunkiCall *call = CFBridgingRelease(data);
  [call letGo];
}

#ifdef BUNKI_STAND_IN

// Answers with STAND_IN_WORD after STAND_IN_MS, or never without a word.
static void Ask(BunkiCall *call, bool reading) {
  const char *word = getenv("STAND_IN_WORD");
  const char *ms = getenv("STAND_IN_MS");
  if (word == NULL) {
    return;
  }
  dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (ms == NULL ? 0 : atoll(ms)) * NSEC_PER_MSEC), dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
    [call answer:word];
  });
}

#else

static const char *Word(UNAuthorizationStatus status) {
  switch (status) {
    case UNAuthorizationStatusNotDetermined:
      return "not_asked";
    case UNAuthorizationStatusDenied:
      return "refused";
    case UNAuthorizationStatusAuthorized:
    case UNAuthorizationStatusProvisional:
      return "allowed";
    default:
      return "unknown";
  }
}

// The kinds asked for are those Electron asks for: banner, sound and badge.
static void Ask(BunkiCall *call, bool reading) {
  // Outside an app bundle currentNotificationCenter ends the program: it
  // throws where no @catch here can reach.
  if ([NSBundle mainBundle].bundleIdentifier == nil) {
    [call answer:reading ? "unknown" : "refused"];
    return;
  }
  @try {
    UNUserNotificationCenter *center = [UNUserNotificationCenter currentNotificationCenter];
    if (reading) {
      [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        [call answer:Word(settings.authorizationStatus)];
      }];
    } else {
      [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert | UNAuthorizationOptionSound | UNAuthorizationOptionBadge
                            completionHandler:^(BOOL granted, NSError *error) {
                              [call answer:granted ? "allowed" : "refused"];
                            }];
    }
  } @catch (NSException *e) {
    [call answer:reading ? "unknown" : "refused"];
  }
}

#endif

static napi_value Start(napi_env env, napi_callback_info info, bool reading) {
  @autoreleasepool {
    size_t argc = 1;
    napi_value fn, name;
    napi_valuetype type = napi_undefined;
    if (napi_get_cb_info(env, info, &argc, &fn, NULL, NULL) != napi_ok || argc < 1 || napi_typeof(env, fn, &type) != napi_ok || type != napi_function) {
      napi_throw_type_error(env, NULL, "a function is needed");
      return NULL;
    }
    BunkiCall *call = [BunkiCall new];
    napi_create_string_utf8(env, "bunki mac-notify", NAPI_AUTO_LENGTH, &name);
    void *held = (void *)CFBridgingRetain(call);
    if (napi_create_threadsafe_function(env, fn, NULL, name, 0, 1, held, Finalize, NULL, CallBack, &call->_fn) != napi_ok) {
      CFRelease(held);
      napi_throw_error(env, NULL, "the call couldn't be made");
      return NULL;
    }
    napi_unref_threadsafe_function(env, call->_fn);
    Ask(call, reading);
    return NULL;
  }
}

static napi_value Read(napi_env env, napi_callback_info info) {
  return Start(env, info, true);
}

static napi_value Request(napi_env env, napi_callback_info info) {
  return Start(env, info, false);
}

NAPI_MODULE_INIT() {
  napi_value fn;
  if (napi_create_function(env, "read", NAPI_AUTO_LENGTH, Read, NULL, &fn) == napi_ok) {
    napi_set_named_property(env, exports, "read", fn);
  }
  if (napi_create_function(env, "ask", NAPI_AUTO_LENGTH, Request, NULL, &fn) == napi_ok) {
    napi_set_named_property(env, exports, "ask", fn);
  }
  return exports;
}
