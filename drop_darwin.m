//go:build darwin && cgo

#import <AppKit/AppKit.h>
#include "_cgo_export.h"

// The application owns a single Gio content view. Extend it without adding
// a transparent subview that could intercept normal editor mouse events.
@interface GioView : NSView
@end

@interface GioView (PDFStampFiles) <NSDraggingDestination>
@end

@implementation GioView (PDFStampFiles)
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {
    return [sender draggingSourceOperationMask] & NSDragOperationCopy;
}
- (BOOL)performDragOperation:(id<NSDraggingInfo>)sender {
    NSArray *files = [[sender draggingPasteboard]
        readObjectsForClasses:@[[NSURL class]]
        options:@{NSPasteboardURLReadingFileURLsOnlyKey: @YES}];
    if (!files.count) return NO;
    NSURL *url = files.firstObject;
    pdfstampDrop(files.count == 1 ? (char *)url.fileSystemRepresentation : "");
    return YES;
}
@end

void pdfstampListen(uintptr_t ref) {
    NSView *view = (__bridge NSView *)(void *)ref;
    [view registerForDraggedTypes:@[NSPasteboardTypeFileURL]];
}
