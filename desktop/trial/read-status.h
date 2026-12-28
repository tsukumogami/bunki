// What macOS says about the calling program's own notifications, as JSON.
// Trial only. It asks for no permission and changes nothing.
#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>

static NSString *StatusName(UNAuthorizationStatus s) {
  switch (s) {
    case UNAuthorizationStatusNotDetermined: return @"not asked yet";
    case UNAuthorizationStatusDenied: return @"refused";
    case UNAuthorizationStatusAuthorized: return @"allowed";
    case UNAuthorizationStatusProvisional: return @"provisional";
    default: return [NSString stringWithFormat:@"unknown %ld", (long)s];
  }
}

static NSString *SettingName(UNNotificationSetting s) {
  switch (s) {
    case UNNotificationSettingNotSupported: return @"not supported";
    case UNNotificationSettingDisabled: return @"off";
    case UNNotificationSettingEnabled: return @"on";
    default: return [NSString stringWithFormat:@"unknown %ld", (long)s];
  }
}

static NSString *StyleName(UNAlertStyle s) {
  switch (s) {
    case UNAlertStyleNone: return @"none";
    case UNAlertStyleBanner: return @"banner";
    case UNAlertStyleAlert: return @"alert";
    default: return [NSString stringWithFormat:@"unknown %ld", (long)s];
  }
}

static NSString *ReadStatus(void) {
  __block NSDictionary *answer = nil;
  NSDate *start = [NSDate date];
  @try {
    dispatch_semaphore_t done = dispatch_semaphore_create(0);
    [[UNUserNotificationCenter currentNotificationCenter]
        getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *s) {
          answer = @{
            @"status" : StatusName(s.authorizationStatus),
            @"alertStyle" : StyleName(s.alertStyle),
            @"alert" : SettingName(s.alertSetting),
            @"center" : SettingName(s.notificationCenterSetting),
          };
          dispatch_semaphore_signal(done);
        }];
    if (dispatch_semaphore_wait(done, dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC)) != 0) {
      return @"{\"status\":\"no answer within 5 seconds\"}";
    }
  } @catch (NSException *e) {
    answer = @{@"status" : @"exception", @"why" : e.reason ?: e.name};
  }
  NSMutableDictionary *all = [answer mutableCopy];
  all[@"bundle"] = NSBundle.mainBundle.bundleIdentifier ?: @"(none)";
  all[@"ms"] = @((long)(-[start timeIntervalSinceNow] * 1000));
  NSData *json = [NSJSONSerialization dataWithJSONObject:all options:NSJSONWritingSortedKeys error:nil];
  return [[NSString alloc] initWithData:json encoding:NSUTF8StringEncoding];
}
