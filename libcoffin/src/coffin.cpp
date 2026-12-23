/**
 * @file coffin.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief C interface implementation for libcoffin.
 *
 * All functions are stubs that return COFFIN_ERR_INTERNAL until the
 * corresponding C++ components are implemented. No exception crosses
 * this interface.
 */

#include "coffin/coffin.h"

extern "C" {

/**
 * @name coffin_create
 * @brief Stub: create a container without starting its binary.
 * @param id Container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_create(const char* /*id*/, const char* /*bundle_path*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_start
 * @brief Stub: start the binary in a previously created container.
 * @param id Container identifier.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_start(const char* /*id*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_run
 * @brief Stub: create and start a container in one step.
 * @param id Container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_run(const char* /*id*/, const char* /*bundle_path*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_state
 * @brief Stub: report the state of a container.
 * @param id Container identifier.
 * @param out_buf Buffer to receive the JSON state.
 * @param buf_len Length of the output buffer.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_state(const char* /*id*/, char* /*out_buf*/, int /*buf_len*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_list
 * @brief Stub: list all containers.
 * @param out_buf Buffer to receive the JSON list.
 * @param buf_len Length of the output buffer.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_list(char* /*out_buf*/, int /*buf_len*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_kill
 * @brief Stub: send a signal to a container.
 * @param id Container identifier.
 * @param signal Signal number to send.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_kill(const char* /*id*/, int /*signal*/) {
    return COFFIN_ERR_INTERNAL;
}

/**
 * @name coffin_delete
 * @brief Stub: remove a container and all of its resources.
 * @param id Container identifier.
 * @param force Non-zero to also stop a running container.
 * @return COFFIN_ERR_INTERNAL (not yet implemented).
 */
int coffin_delete(const char* /*id*/, int /*force*/) {
    return COFFIN_ERR_INTERNAL;
}

} // extern "C"
