// The add-on the packaged app loads: one function, status(). Trial only.
#include <node_api.h>
#import "read-status.h"

static napi_value Status(napi_env env, napi_callback_info info) {
  @autoreleasepool {
    napi_value out = NULL;
    napi_create_string_utf8(env, ReadStatus().UTF8String, NAPI_AUTO_LENGTH, &out);
    return out;
  }
}

NAPI_MODULE_INIT() {
  napi_value fn;
  if (napi_create_function(env, "status", NAPI_AUTO_LENGTH, Status, NULL, &fn) == napi_ok) {
    napi_set_named_property(env, exports, "status", fn);
  }
  return exports;
}
