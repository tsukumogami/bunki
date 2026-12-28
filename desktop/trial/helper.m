// The same read as a program of its own, to see for whom macOS answers it.
// Trial only.
#include <stdio.h>
#import "read-status.h"

int main(void) {
  @autoreleasepool {
    printf("%s\n", ReadStatus().UTF8String);
  }
  return 0;
}
