# Standalone CMake build for libsigrok4DSL as a static library.
# Used by logicanalyzer-mcp's `make build-full` target.
cmake_minimum_required(VERSION 3.10)
project(libsigrok4DSL C)

set(DSVIEW_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../DSView")
set(SIGROK_DIR "${DSVIEW_DIR}/libsigrok4DSL")

# Find system dependencies via pkg-config
find_package(PkgConfig REQUIRED)
pkg_check_modules(GLIB REQUIRED glib-2.0)
pkg_check_modules(LIBUSB REQUIRED libusb-1.0)

# zlib — try pkg-config first, fall back to find_package
pkg_check_modules(ZLIB zlib)
if(NOT ZLIB_FOUND)
    find_package(ZLIB REQUIRED)
endif()

# Source files (matches DSView's CMakeLists.txt)
set(SOURCES
    ${SIGROK_DIR}/version.c
    ${SIGROK_DIR}/strutil.c
    ${SIGROK_DIR}/std.c
    ${SIGROK_DIR}/session_driver.c
    ${SIGROK_DIR}/session.c
    ${SIGROK_DIR}/log.c
    ${SIGROK_DIR}/hwdriver.c
    ${SIGROK_DIR}/error.c
    ${SIGROK_DIR}/backend.c
    ${SIGROK_DIR}/output/output.c
    ${SIGROK_DIR}/input/input.c
    ${SIGROK_DIR}/hardware/demo/demo.c
    ${SIGROK_DIR}/input/in_binary.c
    ${SIGROK_DIR}/input/in_vcd.c
    ${SIGROK_DIR}/input/in_wav.c
    ${SIGROK_DIR}/output/csv.c
    ${SIGROK_DIR}/output/gnuplot.c
    ${SIGROK_DIR}/output/srzip.c
    ${SIGROK_DIR}/output/vcd.c
    ${SIGROK_DIR}/hardware/DSL/dslogic.c
    ${SIGROK_DIR}/hardware/common/usb.c
    ${SIGROK_DIR}/hardware/common/ezusb.c
    ${SIGROK_DIR}/trigger.c
    ${SIGROK_DIR}/dsdevice.c
    ${SIGROK_DIR}/hardware/DSL/dscope.c
    ${SIGROK_DIR}/hardware/DSL/command.c
    ${SIGROK_DIR}/hardware/DSL/dsl.c
    ${SIGROK_DIR}/lib_main.c
)

add_library(sigrok4dsl STATIC ${SOURCES})

# DSView uses #include <libusb-1.0/libusb.h> so we need the parent of the pkg-config include dir
foreach(_dir ${LIBUSB_INCLUDE_DIRS})
    get_filename_component(_parent "${_dir}" DIRECTORY)
    list(APPEND LIBUSB_PARENT_DIRS "${_parent}")
endforeach()

target_include_directories(sigrok4dsl PUBLIC
    ${SIGROK_DIR}
    ${DSVIEW_DIR}/common
    ${GLIB_INCLUDE_DIRS}
    ${LIBUSB_INCLUDE_DIRS}
    ${LIBUSB_PARENT_DIRS}
)
if(ZLIB_INCLUDE_DIRS)
    target_include_directories(sigrok4dsl PUBLIC ${ZLIB_INCLUDE_DIRS})
endif()

target_compile_definitions(sigrok4dsl PRIVATE
    HAVE_LIBUSB_1_0=1
)

# Suppress warnings from third-party code
target_compile_options(sigrok4dsl PRIVATE -w)

# Install library and headers
install(TARGETS sigrok4dsl ARCHIVE DESTINATION lib)
install(FILES
    ${SIGROK_DIR}/libsigrok.h
    ${SIGROK_DIR}/config.h
    ${SIGROK_DIR}/log.h
    DESTINATION include/libsigrok
)
