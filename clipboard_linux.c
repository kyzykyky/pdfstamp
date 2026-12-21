//go:build linux && cgo

#include <X11/Xlib.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

// Read on an independent connection so a slow clipboard owner never blocks
// Gio. Large selections are transferred in chunks using the ICCCM INCR protocol.
static int waitSelection(Display *d,Atom property,int chunks,time_t end){
    XEvent ev;
    struct pollfd fd={ConnectionNumber(d),POLLIN,0};
    while(time(NULL)<end){
        if(!XPending(d)){
            if(poll(&fd,1,500)<=0)continue;
            if(!XPending(d))continue;
        }
        XNextEvent(d,&ev);
        if(!chunks && ev.type==SelectionNotify)return ev.xselection.property==property;
        if(chunks && ev.type==PropertyNotify && ev.xproperty.atom==property &&
            ev.xproperty.state==PropertyNewValue)return 1;
    }
    return 0;
}

int pdfstampReadX(unsigned char **out,int *size,int limit){
    Display *d=XOpenDisplay(NULL);
    if(!d)return 0;
    const char *targets[]={"text/uri-list","image/png","image/jpeg","image/bmp","image/tiff","image/webp",NULL};
    Window w=XCreateSimpleWindow(d,DefaultRootWindow(d),0,0,1,1,0,0,0);
    XSelectInput(d,w,PropertyChangeMask);
    Atom sel=XInternAtom(d,"CLIPBOARD",False),prop=XInternAtom(d,"PDFSTAMP_PASTE",False);
    Atom incr=XInternAtom(d,"INCR",False);
    time_t end=time(NULL)+5;
    int kind=0;
    for(int i=0;targets[i] && time(NULL)<end;i++){
        Atom target=XInternAtom(d,targets[i],False);
        XConvertSelection(d,sel,target,prop,w,CurrentTime);
        XFlush(d);
        if(!waitSelection(d,prop,0,end))continue;
        int chunks=0;
        do{
            Atom type;
            int fmt;
            unsigned long count,left;
            unsigned char *data=NULL;
            if(XGetWindowProperty(d,w,prop,0,limit/4,True,AnyPropertyType,&type,&fmt,&count,&left,&data)!=Success)goto done;
            if(type==incr&&!chunks){XFree(data);chunks=1;continue;}
            if(type!=target||fmt!=8||left||count>(unsigned long)(limit-*size)){XFree(data);goto done;}
            if(count){
                unsigned char *buf=realloc(*out,*size+count);
                if(!buf){XFree(data);goto done;}
                *out=buf;
                memcpy(buf+*size,data,count);
                *size+=(int)count;
            }
            XFree(data);
            if(!chunks||!count){kind=i==0?1:2;goto done;}
        }while(waitSelection(d,prop,1,end));
        break;
    }
done:
    XCloseDisplay(d);
    return kind;
}
