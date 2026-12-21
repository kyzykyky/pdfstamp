//go:build linux && cgo

#include <X11/Xlib.h>
#include <X11/Xatom.h>
#include <X11/extensions/Xfixes.h>
#include <poll.h>
#include <errno.h>
#include "_cgo_export.h"

static void reply(Display *d,Window src,Atom msg,Window window,long flags,Atom action,int finished) {
    XEvent e={0};
    e.xclient.type=ClientMessage;
    e.xclient.window=src;
    e.xclient.format=32;
    e.xclient.message_type=msg;
    e.xclient.data.l[0]=window;
    e.xclient.data.l[1]=flags;
    e.xclient.data.l[finished?2:4]=action;
    XSendEvent(d,src,False,NoEventMask,&e);
    XFlush(d);
}

// A proxy on a separate connection receives XDND without competing with
// Gio for keyboard, pointer or clipboard events on its Display.
void pdfstampX11(uintptr_t window,int stop) {
    Display *d=XOpenDisplay(NULL);
    if(!d) return;
    Window target=window,proxy=XCreateSimpleWindow(d,DefaultRootWindow(d),0,0,1,1,0,0,0);
    #define ATOM(s) XInternAtom(d,s,False)
    Atom proxyKey=ATOM("XdndProxy"),aware=ATOM("XdndAware"),enter=ATOM("XdndEnter"),
        leave=ATOM("XdndLeave"),pos=ATOM("XdndPosition"),drop=ATOM("XdndDrop"),
        status=ATOM("XdndStatus"),finished=ATOM("XdndFinished"),copy=ATOM("XdndActionCopy"),
        sel=ATOM("XdndSelection"),uri=ATOM("text/uri-list"),types=ATOM("XdndTypeList");
    unsigned long version=5;
    XChangeProperty(d,proxy,proxyKey,XA_WINDOW,32,PropModeReplace,(unsigned char*)&proxy,1);
    XChangeProperty(d,proxy,aware,XA_ATOM,32,PropModeReplace,(unsigned char*)&version,1);
    XChangeProperty(d,target,proxyKey,XA_WINDOW,32,PropModeReplace,(unsigned char*)&proxy,1);
    XChangeProperty(d,target,aware,XA_ATOM,32,PropModeReplace,(unsigned char*)&version,1);
    int base=-1,error;
    if(XFixesQueryExtension(d,&base,&error))
        XFixesSelectSelectionInput(d,proxy,ATOM("CLIPBOARD"),XFixesSetSelectionOwnerNotifyMask);
    XFlush(d);
    Window src=None;
    int accept=0;
    struct pollfd fds[]={{ConnectionNumber(d),POLLIN,0},{stop,POLLIN,0}};
    for(;;){
        if(!XPending(d)){
            if(poll(fds,2,-1)<0){if(errno==EINTR)continue;break;}
            if(fds[1].revents||!(fds[0].revents&POLLIN))break;
            if(!XPending(d))continue;
        }
        XEvent e;
        XNextEvent(d,&e);
        if(base>=0 && e.type==base+XFixesSelectionNotify){pdfstampClipboardChanged();continue;}
        Atom type;
        int fmt;
        unsigned long n,left;
        unsigned char *data=NULL;
        if(e.type==ClientMessage){
            long *p=e.xclient.data.l;
            Atom msg=e.xclient.message_type;
            if(msg==enter){
                src=p[0];accept=0;
                if(p[1]&1){
                    if(XGetWindowProperty(d,src,types,0,512,False,XA_ATOM,&type,&fmt,&n,&left,&data)==Success&&fmt==32)
                        for(unsigned long i=0;i<n;i++)if(((Atom*)data)[i]==uri)accept=1;
                    if(data)XFree(data);
                }else accept=p[2]==uri||p[3]==uri||p[4]==uri;
            }else if(src && src==(Window)p[0]){
                if(msg==leave)src=None;
                else if(msg==pos)reply(d,src,status,target,accept?3:2,accept?copy:None,0);
                else if(msg==drop){
                    if(accept){
                        XConvertSelection(d,sel,uri,sel,proxy,p[2]);
                        XFlush(d);
                    }else reply(d,src,finished,target,0,None,1);
                }
            }
        }else if(e.type==SelectionNotify && src && e.xselection.selection==sel){
            int ok=e.xselection.property==sel&&XGetWindowProperty(d,proxy,sel,0,16384,True,uri,&type,&fmt,&n,&left,&data)==Success&&type==uri&&fmt==8&&!left&&n;
            if(ok)pdfstampURIs((char*)data,(int)n);
            if(data)XFree(data);
            reply(d,src,finished,target,ok,ok?copy:None,1);
            src=None;
        }
    }
    XCloseDisplay(d);
}
