/**
 * @file coffin.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief C interface for libcoffin.
 *
 * This header declares the C-compatible functions that zombied calls through
 * cgo. No exception crosses this interface; each C++ exception is converted
 * into an error code and a message.
 */

#ifndef COFFIN_COFFIN_H
#define COFFIN_COFFIN_H

#ifdef __cplusplus
extern "C" {
#endif

/**
 * @name coffin_errc
 * @brief Error codes returned by the C interface.
 */
enum coffin_errc {
    COFFIN_OK = 0,
    COFFIN_ERR_INVALID_ARGUMENT = 1,
    COFFIN_ERR_NOT_FOUND = 2,
    COFFIN_ERR_ALREADY_EXISTS = 3,
    COFFIN_ERR_INTERNAL = 4
};

/**
 * @name coffin_create
 * @brief Create a container without starting its binary.
 * @param id Null-terminated container identifier.
 * @param bundle_path Null-terminated path to the OCI bundle directory.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_create(const char* id, const char* bundle_path);

/**
 * @name coffin_start
 * @brief Start the binary in a previously created container.
 * @param id Null-terminated container identifier.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_start(const char* id);

/**
 * @name coffin_run
 * @brief Create and start a container in one step.
 * @param id Null-terminated container identifier.
 * @param bundle_path Null-terminated path to the OCI bundle directory.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_run(const char* id, const char* bundle_path);

/**
 * @name coffin_state
 * @brief Report the state of a container.
 * @param id Null-terminated container identifier.
 * @param out_buf Buffer to receive the JSON state.
 * @param buf_len Length of the output buffer.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_state(const char* id, char* out_buf, int buf_len);

/**
 * @name coffin_list
 * @brief List all containers.
 * @param out_buf Buffer to receive the JSON list.
 * @param buf_len Length of the output buffer.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_list(char* out_buf, int buf_len);

/**
 * @name coffin_kill
 * @brief Send a signal to a container.
 * @param id Null-terminated container identifier.
 * @param signal Signal number to send (e.g. SIGKILL).
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_kill(const char* id, int signal);

/**
 * @name coffin_delete
 * @brief Remove a container and all of its resources.
 * @param id Null-terminated container identifier.
 * @param force Non-zero to also stop a running container.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_delete(const char* id, int force);

#ifdef __cplusplus
} // extern "C"
#endif

#endif // COFFIN_COFFIN_H
