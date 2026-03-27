#ifndef DSLOGIC_BRIDGE_H
#define DSLOGIC_BRIDGE_H

#include <stdint.h>

// Device info (GLib-free)
typedef struct {
    uint64_t handle;
    char name[150];
    char driver_name[20];
    int dev_type;
} bridge_device_info;

// Sample data buffer
typedef struct {
    uint8_t *data;
    uint64_t length;
    uint64_t sample_count;
    int num_channels;
} bridge_sample_data;

// Initialize the library
int bridge_init(const char *firmware_dir, const char *user_dir);

// Cleanup
int bridge_exit(void);

// List devices, returns count. Caller must free list with bridge_free_device_list.
int bridge_list_devices(bridge_device_info **out_list, int *out_count);

// Free device list
void bridge_free_device_list(bridge_device_info *list);

// Activate device by index
int bridge_activate_device(int index);

// Get active device info
int bridge_get_active_device_info(bridge_device_info *info);

// Configure sample rate (Hz)
int bridge_set_sample_rate(uint64_t rate);

// Configure sample count / capture depth
int bridge_set_sample_count(uint64_t count);

// Enable/disable channel
int bridge_enable_channel(int index, int enable);

// Set channel name
int bridge_set_channel_name(int index, const char *name);

// Start capture (blocking — returns when done or stopped)
int bridge_start_capture(void);

// Stop capture
int bridge_stop_capture(void);

// Check if capturing
int bridge_is_capturing(void);

// Get captured data (after capture completes). Caller must free with bridge_free_sample_data.
int bridge_get_sample_data(bridge_sample_data *out);

// Free sample data
void bridge_free_sample_data(bridge_sample_data *data);

// Release device
int bridge_release_device(void);

#endif
