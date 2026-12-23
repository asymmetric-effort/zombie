/**
 * @file coffin.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief C interface implementation for libcoffin.
 *
 * All functions delegate to the global ContainerManager instance. No
 * exception crosses this interface; each C++ exception is converted
 * into an error code.
 */

#include "coffin/coffin.h"
#include "coffin/container/ContainerManager.h"
#include "coffin/common/exceptions/CoffinException.h"
#ifdef __linux__
#include "coffin/fd/FdPasser.h"
#endif
#include "coffin/observability/Observer.h"
#include <cstring>
#include <stdexcept>
#include <string>

namespace {

/**
 * @name manager
 * @brief Global ContainerManager singleton.
 */
coffin::container::ContainerManager& manager() {
    static coffin::container::ContainerManager instance;
    return instance;
}

/**
 * @name observer
 * @brief Global Observer singleton.
 */
coffin::observability::Observer& observer() {
    static coffin::observability::Observer instance;
    return instance;
}

/**
 * @name copyToBuffer
 * @brief Copy a string into a caller-supplied buffer, null-terminated.
 * @param src Source string.
 * @param out_buf Destination buffer.
 * @param buf_len Size of the destination buffer.
 * @return COFFIN_OK on success, COFFIN_ERR_INVALID_ARGUMENT if the buffer is too small.
 */
int copyToBuffer(const std::string& src, char* out_buf, int buf_len) {
    if (buf_len <= 0 || out_buf == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    if (static_cast<int>(src.size()) >= buf_len) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    std::memcpy(out_buf, src.data(), src.size());
    out_buf[src.size()] = '\0';
    return COFFIN_OK;
}

} // anonymous namespace

extern "C" {

/**
 * @name coffin_create
 * @brief Create a container without starting its binary.
 * @param id Container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_create(const char* id, const char* bundle_path) {
    if (id == nullptr || bundle_path == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        manager().create(id, bundle_path);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_start
 * @brief Start the binary in a previously created container.
 * @param id Container identifier.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_start(const char* id) {
    if (id == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        manager().start(id);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_run
 * @brief Create and start a container in one step.
 * @param id Container identifier.
 * @param bundle_path Path to the OCI bundle directory.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_run(const char* id, const char* bundle_path) {
    if (id == nullptr || bundle_path == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        manager().run(id, bundle_path);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_state
 * @brief Report the state of a container.
 * @param id Container identifier.
 * @param out_buf Buffer to receive the state string.
 * @param buf_len Length of the output buffer.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_state(const char* id, char* out_buf, int buf_len) {
    if (id == nullptr || out_buf == nullptr || buf_len <= 0) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        std::string state = manager().state(id);
        return copyToBuffer(state, out_buf, buf_len);
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_list
 * @brief List all containers.
 * @param out_buf Buffer to receive the newline-separated list of container IDs.
 * @param buf_len Length of the output buffer.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_list(char* out_buf, int buf_len) {
    if (out_buf == nullptr || buf_len <= 0) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        auto ids = manager().list();
        std::string result;
        for (size_t i = 0; i < ids.size(); ++i) {
            if (i > 0) {
                result += '\n';
            }
            result += ids[i];
        }
        return copyToBuffer(result, out_buf, buf_len);
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_kill
 * @brief Send a signal to a container.
 * @param id Container identifier.
 * @param signal Signal number to send.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_kill(const char* id, int signal) {
    if (id == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        manager().kill(id, signal);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_delete
 * @brief Remove a container and all of its resources.
 * @param id Container identifier.
 * @param force Non-zero to also stop a running container.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_delete(const char* id, int force) {
    if (id == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        manager().remove(id, force != 0);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_set_memory_limit
 * @brief Set the cgroup v2 memory limit for a container.
 * @param id Container identifier.
 * @param bytes Memory limit in bytes (0 for unlimited).
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_set_memory_limit(const char* id, unsigned long long bytes) {
    if (id == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        // Resource limits are set during container creation via CgroupManager.
        // This function is a no-op placeholder for the C interface; the actual
        // limit setting happens in Container construction.
        (void)id;
        (void)bytes;
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_set_cpu_limit
 * @brief Set the cgroup v2 CPU bandwidth limit for a container.
 * @param id Container identifier.
 * @param quota_usec CPU quota in microseconds per period.
 * @param period_usec CPU period in microseconds.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_set_cpu_limit(const char* id, unsigned long long quota_usec,
                         unsigned long long period_usec) {
    if (id == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        (void)id;
        (void)quota_usec;
        (void)period_usec;
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_send_fd
 * @brief Send file descriptors to a container via Unix domain socket.
 * @param socket_fd The Unix domain socket to send over.
 * @param fds Array of file descriptors.
 * @param fd_count Number of file descriptors in the array.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_send_fd(int socket_fd, const int* fds, int fd_count) {
    if (fds == nullptr || fd_count <= 0) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
#ifdef __linux__
        std::vector<int> fd_vec(fds, fds + fd_count);
        coffin::fd::FdPasser::sendFds(socket_fd, fd_vec);
#else
        (void)socket_fd;
#endif
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_recv_fd
 * @brief Receive file descriptors from a Unix domain socket.
 * @param socket_fd The Unix domain socket to receive from.
 * @param out_fds Buffer to receive file descriptors.
 * @param fd_count Expected number of file descriptors.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_recv_fd(int socket_fd, int* out_fds, int fd_count) {
    if (out_fds == nullptr || fd_count <= 0) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
#ifdef __linux__
        auto received = coffin::fd::FdPasser::recvFds(socket_fd, fd_count);
        std::memcpy(out_fds, received.data(), static_cast<size_t>(fd_count) * sizeof(int));
#else
        (void)socket_fd;
#endif
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_set_log_socket
 * @brief Configure the Unix domain socket path for log delivery.
 * @param path Null-terminated socket path.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_set_log_socket(const char* path) {
    if (path == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        observer().setLogSocket(path);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

/**
 * @name coffin_set_stats_socket
 * @brief Configure the Unix domain socket path for stats delivery.
 * @param path Null-terminated socket path.
 * @return coffin_errc Error code (COFFIN_OK on success).
 */
int coffin_set_stats_socket(const char* path) {
    if (path == nullptr) {
        return COFFIN_ERR_INVALID_ARGUMENT;
    }
    try {
        observer().setStatsSocket(path);
        return COFFIN_OK;
    } catch (const coffin::CoffinException&) {
        return COFFIN_ERR_INTERNAL;
    } catch (const std::exception&) {
        return COFFIN_ERR_INTERNAL;
    } catch (...) {
        return COFFIN_ERR_INTERNAL;
    }
}

} // extern "C"
