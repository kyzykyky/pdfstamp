package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>

static char *preferredLanguages(void) {
    @autoreleasepool {
        NSString *names = [[NSLocale preferredLanguages] componentsJoinedByString:@":"];
        const char *s = [names UTF8String];
        return s ? strdup(s) : NULL;
    }
}
*/
import "C"

import (
	"strings"
	"unsafe"
)

func systemLanguages() []string {
	names := C.preferredLanguages()
	if names == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(names))
	return strings.Split(C.GoString(names), ":")
}
