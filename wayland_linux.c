//go:build linux && cgo

#include <wayland-client.h>
#include <string.h>
#include <unistd.h>
#include <fcntl.h>
#include "_cgo_export.h"

// Listen on the existing display's event queue. Gio retains its own data
// device for clipboard operations. Only the current drag offer is accepted.
static struct wl_surface *target;
static struct wl_data_device_manager *manager;
static struct wl_seat *seat;
static struct wl_data_device *device;
static struct wl_data_offer *drag,*clipboard;
static const char mime[]="text/uri-list";

static const char *targets[]={"text/uri-list","image/png","image/jpeg","image/bmp","image/tiff","image/webp",NULL};
static void format(void *ctx,struct wl_data_offer *o,const char *type){
    const char *old=wl_data_offer_get_user_data(o);
    for(int i=0;targets[i]&&targets[i]!=old;i++){
        if(!strcmp(type,targets[i])){wl_data_offer_set_user_data(o,(void*)targets[i]);break;}
    }
}
static void actions(void *ctx,struct wl_data_offer *o,uint32_t value){}
static const struct wl_data_offer_listener formats={format,actions,actions};
static void offer(void *ctx,struct wl_data_device *d,struct wl_data_offer *o){
    wl_data_offer_add_listener(o,&formats,NULL);
}
static void leave(void *ctx,struct wl_data_device *d){
    if(drag)wl_data_offer_destroy(drag);
    drag=NULL;
}
static void enter(void *ctx,struct wl_data_device *d,uint32_t serial,struct wl_surface *s,
                  wl_fixed_t x,wl_fixed_t y,struct wl_data_offer *o){
    leave(ctx,d);
    if(!o)return;
    if(s!=target||wl_data_offer_get_user_data(o)!=targets[0]){
        wl_data_offer_destroy(o);
        return;
    }
    drag=o;
    wl_data_offer_set_actions(o,WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY,WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY);
    wl_data_offer_accept(o,serial,mime);
}
static void motion(void *ctx,struct wl_data_device *d,uint32_t time,wl_fixed_t x,wl_fixed_t y){}
static void drop(void *ctx,struct wl_data_device *d){
    int fd[2];
    if(!drag)return;
    if(pipe(fd)==0){
        fcntl(fd[0],F_SETFD,FD_CLOEXEC);
        wl_data_offer_receive(drag,mime,fd[1]);
        close(fd[1]);
        pdfstampReadFD(fd[0]);
        wl_data_offer_finish(drag);
    }
    leave(ctx,d);
}
static void selection(void *ctx,struct wl_data_device *d,struct wl_data_offer *o){
    if(clipboard)wl_data_offer_destroy(clipboard);
    clipboard=o;
    pdfstampClipboardChanged();
}
static const struct wl_data_device_listener events={offer,enter,leave,motion,drop,selection};
static void global(void *ctx,struct wl_registry *r,uint32_t id,const char *name,uint32_t version){
    if(!seat&&!strcmp(name,"wl_seat"))seat=wl_registry_bind(r,id,&wl_seat_interface,1);
    if(!manager&&version>=3&&!strcmp(name,"wl_data_device_manager"))
        manager=wl_registry_bind(r,id,&wl_data_device_manager_interface,3);
    if(!device&&manager&&seat){
        device=wl_data_device_manager_get_data_device(manager,seat);
        wl_data_device_add_listener(device,&events,NULL);
    }
}
static void removed(void *ctx,struct wl_registry *r,uint32_t id){}
static const struct wl_registry_listener registry={global,removed};
void pdfstampWayland(void *display,void *surface){
    static struct wl_registry *r;
    target=surface;
    if(!r){
        r=wl_display_get_registry(display);
        wl_registry_add_listener(r,&registry,NULL);
    }
}

int pdfstampReceive(int fd){
    if(!clipboard)return 0;
    const char *type=wl_data_offer_get_user_data(clipboard);
    if(!type)return 0;
    wl_data_offer_receive(clipboard,type,fd);
    return type==targets[0]?1:2;
}
