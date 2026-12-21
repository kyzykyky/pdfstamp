//go:build darwin && cgo

#import <AppKit/AppKit.h>

uint64_t pdfstampClipVersion(void) {
    return [NSPasteboard generalPasteboard].changeCount;
}

int pdfstampClipboard(void **out,int *size,int limit) {
    @autoreleasepool {
        NSPasteboard *pb=[NSPasteboard generalPasteboard];
        NSArray *urls=[pb readObjectsForClasses:@[[NSURL class]]
            options:@{NSPasteboardURLReadingFileURLsOnlyKey:@YES}];
        if (urls.count>1) return -1;
        NSData *data=nil;
        if (urls.count) {
            NSURL *url=urls.firstObject;
            data=[url.path dataUsingEncoding:NSUTF8StringEncoding];
        } else {
            data=[pb dataForType:NSPasteboardTypePNG];
            if (!data) data=[pb dataForType:NSPasteboardTypeTIFF];
        }
        if (!data.length) return 0;
        if (data.length>limit) return -2;
        *out=malloc(data.length);
        if (!*out) return 0;
        [data getBytes:*out length:data.length];
        *size=(int)data.length;
        return urls.count ? 1 : 2;
    }
}
