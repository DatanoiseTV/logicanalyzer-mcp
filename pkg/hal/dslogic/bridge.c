//go:build cgo && dslogic

// bridge.c — C bridge between Go and libsigrok4DSL
// This wraps the GLib-dependent libsigrok4DSL API into a plain C API.
//
// NOTE: This file compiles as a stub when libsigrok4DSL is not available.
// When building with `make build-full`, the real library is linked and
// the #ifdef HAVE_LIBSIGROK4DSL sections activate.

#include "bridge.h"
#include <stdlib.h>
#include <string.h>
#include <stdio.h>

#ifdef HAVE_LIBSIGROK4DSL
#include <libsigrok/libsigrok.h>
#include <glib.h>

// Global state
static int g_initialized = 0;
static bridge_sample_data g_captured_data = {0};
static volatile int g_capture_done = 0;

// Data feed callback — receives sample data from the device
static void datafeed_callback(const struct sr_dev_inst *sdi,
                               const struct sr_datafeed_packet *packet) {
    if (packet->type == SR_DF_LOGIC) {
        const struct sr_datafeed_logic *logic = packet->payload;
        // Accumulate data
        size_t new_len = g_captured_data.length + logic->length;
        g_captured_data.data = realloc(g_captured_data.data, new_len);
        memcpy(g_captured_data.data + g_captured_data.length,
               logic->data, logic->length);
        g_captured_data.length = new_len;
        g_captured_data.num_channels = logic->unitsize * 8;
        if (logic->unitsize > 0) {
            g_captured_data.sample_count = new_len / logic->unitsize;
        }
    }
    if (packet->type == SR_DF_END) {
        g_capture_done = 1;
    }
}

// Event callback
static void event_callback(int event) {
    if (event == DS_EV_COLLECT_TASK_END ||
        event == DS_EV_COLLECT_TASK_END_BY_DETACHED ||
        event == DS_EV_COLLECT_TASK_END_BY_ERROR) {
        g_capture_done = 1;
    }
}

int bridge_init(const char *firmware_dir, const char *user_dir) {
    if (g_initialized) return 0;
    int ret = ds_lib_init();
    if (ret != 0) return ret;
    if (firmware_dir) ds_set_firmware_resource_dir(firmware_dir);
    if (user_dir) ds_set_user_data_dir(user_dir);
    ds_set_event_callback(event_callback);
    ds_set_datafeed_callback(datafeed_callback);
    g_initialized = 1;
    return 0;
}

int bridge_exit(void) {
    if (!g_initialized) return 0;
    ds_close_all_device();
    int ret = ds_lib_exit();
    g_initialized = 0;
    return ret;
}

int bridge_list_devices(bridge_device_info **out_list, int *out_count) {
    struct ds_device_base_info *ds_list = NULL;
    int count = 0;
    int ret = ds_get_device_list(&ds_list, &count);
    if (ret != 0) return ret;

    *out_count = count;
    if (count == 0) {
        *out_list = NULL;
        return 0;
    }

    *out_list = calloc(count, sizeof(bridge_device_info));
    for (int i = 0; i < count; i++) {
        (*out_list)[i].handle = ds_list[i].handle;
        strncpy((*out_list)[i].name, ds_list[i].name, sizeof((*out_list)[i].name) - 1);
    }
    g_free(ds_list);
    return 0;
}

void bridge_free_device_list(bridge_device_info *list) {
    free(list);
}

int bridge_activate_device(int index) {
    return ds_active_device_by_index(index);
}

int bridge_get_active_device_info(bridge_device_info *info) {
    struct ds_device_full_info full_info = {0};
    int ret = ds_get_actived_device_info(&full_info);
    if (ret != 0) return ret;
    info->handle = full_info.handle;
    strncpy(info->name, full_info.name, sizeof(info->name) - 1);
    strncpy(info->driver_name, full_info.driver_name, sizeof(info->driver_name) - 1);
    info->dev_type = full_info.dev_type;
    return 0;
}

int bridge_set_sample_rate(uint64_t rate) {
    GVariant *val = g_variant_new_uint64(rate);
    return ds_set_actived_device_config(NULL, NULL, SR_CONF_SAMPLERATE, val);
}

int bridge_set_sample_count(uint64_t count) {
    GVariant *val = g_variant_new_uint64(count);
    return ds_set_actived_device_config(NULL, NULL, SR_CONF_LIMIT_SAMPLES, val);
}

int bridge_enable_channel(int index, int enable) {
    return ds_enable_device_channel_index(index, enable ? TRUE : FALSE);
}

int bridge_set_channel_name(int index, const char *name) {
    return ds_set_device_channel_name(index, name);
}

int bridge_start_capture(void) {
    // Clear previous data
    free(g_captured_data.data);
    memset(&g_captured_data, 0, sizeof(g_captured_data));
    g_capture_done = 0;

    int ret = ds_start_collect();
    if (ret != 0) return ret;

    // Wait for completion
    while (!g_capture_done) {
        g_usleep(10000); // 10ms
    }
    return 0;
}

int bridge_stop_capture(void) {
    return ds_stop_collect();
}

int bridge_is_capturing(void) {
    return ds_is_collecting();
}

int bridge_get_sample_data(bridge_sample_data *out) {
    if (g_captured_data.data == NULL) return -1;
    out->data = malloc(g_captured_data.length);
    memcpy(out->data, g_captured_data.data, g_captured_data.length);
    out->length = g_captured_data.length;
    out->sample_count = g_captured_data.sample_count;
    out->num_channels = g_captured_data.num_channels;
    return 0;
}

void bridge_free_sample_data(bridge_sample_data *data) {
    free(data->data);
    data->data = NULL;
    data->length = 0;
}

int bridge_release_device(void) {
    return ds_release_actived_device();
}

#else
// Stub implementation when libsigrok4DSL is not available
int bridge_init(const char *fw, const char *ud) { return -1; }
int bridge_exit(void) { return 0; }
int bridge_list_devices(bridge_device_info **out_list, int *out_count) { *out_count = 0; *out_list = NULL; return -1; }
void bridge_free_device_list(bridge_device_info *list) { free(list); }
int bridge_activate_device(int index) { return -1; }
int bridge_get_active_device_info(bridge_device_info *info) { return -1; }
int bridge_set_sample_rate(uint64_t rate) { return -1; }
int bridge_set_sample_count(uint64_t count) { return -1; }
int bridge_enable_channel(int index, int enable) { return -1; }
int bridge_set_channel_name(int index, const char *name) { return -1; }
int bridge_start_capture(void) { return -1; }
int bridge_stop_capture(void) { return -1; }
int bridge_is_capturing(void) { return 0; }
int bridge_get_sample_data(bridge_sample_data *out) { return -1; }
void bridge_free_sample_data(bridge_sample_data *data) {}
int bridge_release_device(void) { return -1; }
#endif
