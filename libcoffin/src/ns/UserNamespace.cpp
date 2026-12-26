/**
 * @file UserNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief User namespace creation for rootless containers.
 */

#include <ostream>
#include <sys/types.h>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/UserNamespace.h"

#include <cerrno>
#include <fstream>
#include <string>
#include <unistd.h>

namespace coffin::ns {

/**
 * @name UserNamespace
 * @brief Construct a UserNamespace mapper for the current process.
 */
UserNamespace::UserNamespace() : UserNamespace(0) {}

/**
 * @name UserNamespace
 * @brief Construct a UserNamespace mapper for the given process.
 * @param pid The process ID whose namespace mappings to write. Use 0 for self.
 */
UserNamespace::UserNamespace(pid_t pid) : pid_(pid == 0 ? getpid() : pid), host_uid_(getuid()), host_gid_(getgid()) {}

/**
 * @name setup
 * @brief Write UID and GID mappings for the user namespace.
 * @throws coffin::CoffinException on failure to write mappings.
 */
void UserNamespace::setup() const {
    pid_t const target = pid_;
    denySetgroups(target);
    writeUidMap(target, {.container_id = 0, .host_id = host_uid_, .count = 1});
    writeGidMap(target, {.container_id = 0, .host_id = host_gid_, .count = 1});
}

/**
 * @name hostUid
 * @brief Return the host UID that container root maps to.
 * @return The host UID.
 */
uid_t UserNamespace::hostUid() const noexcept { return host_uid_; }

/**
 * @name hostGid
 * @brief Return the host GID that container root maps to.
 * @return The host GID.
 */
gid_t UserNamespace::hostGid() const noexcept { return host_gid_; }

/**
 * @name writeUidMap
 * @brief Write the uid_map file for the target process.
 * @param pid Target process ID.
 * @param mapping The identifiers to map.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::writeUidMap(pid_t pid, const IdMapping& mapping) {
    std::string const path = "/proc/" + std::to_string(pid) + "/uid_map";
    std::string const line = std::to_string(mapping.container_id) + " " + std::to_string(mapping.host_id) + " " +
                             std::to_string(mapping.count) + "\n";

    std::ofstream file(path);
    if (!file.is_open()) {
        throw SystemException("failed to open " + path, errno);
    }
    // The kernel reports a refused mapping only when the data is written.
    file << line << std::flush;
    if (!file.good()) {
        throw SystemException("failed to write uid_map", errno);
    }
}

/**
 * @name writeGidMap
 * @brief Write the gid_map file for the target process.
 * @param pid Target process ID.
 * @param mapping The identifiers to map.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::writeGidMap(pid_t pid, const IdMapping& mapping) {
    std::string const path = "/proc/" + std::to_string(pid) + "/gid_map";
    std::string const line = std::to_string(mapping.container_id) + " " + std::to_string(mapping.host_id) + " " +
                             std::to_string(mapping.count) + "\n";

    std::ofstream file(path);
    if (!file.is_open()) {
        throw SystemException("failed to open " + path, errno);
    }
    // The kernel reports a refused mapping only when the data is written.
    file << line << std::flush;
    if (!file.good()) {
        throw SystemException("failed to write gid_map", errno);
    }
}

/**
 * @name denySetgroups
 * @brief Write "deny" to /proc/<pid>/setgroups.
 * @param pid Target process ID.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::denySetgroups(pid_t pid) {
    std::string const path = "/proc/" + std::to_string(pid) + "/setgroups";
    std::ofstream file(path);
    if (!file.is_open()) {
        // setgroups file may not exist on older kernels; this is non-fatal.
        return;
    }
    file << "deny" << std::flush;
    if (!file.good()) {
        throw SystemException("failed to write setgroups deny", errno);
    }
}

}  // namespace coffin::ns

#endif  // __linux__
