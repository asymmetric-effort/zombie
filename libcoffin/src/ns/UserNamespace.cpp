/**
 * @file UserNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief User namespace creation for rootless containers.
 */

#ifdef __linux__

#include "coffin/ns/UserNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
#include <fstream>
#include <string>
#include <unistd.h>

namespace coffin::ns {

/**
 * @name UserNamespace
 * @brief Construct a UserNamespace mapper for the given process.
 * @param pid The process ID whose namespace mappings to write. Use 0 for self.
 */
UserNamespace::UserNamespace(pid_t pid)
    : pid_(pid == 0 ? getpid() : pid)
    , host_uid_(getuid())
    , host_gid_(getgid()) {}

/**
 * @name setup
 * @brief Write UID and GID mappings for the user namespace.
 * @throws coffin::CoffinException on failure to write mappings.
 */
void UserNamespace::setup() {
    pid_t target = pid_;
    denySetgroups(target);
    writeUidMap(target, 0, host_uid_, 1);
    writeGidMap(target, 0, host_gid_, 1);
}

/**
 * @name hostUid
 * @brief Return the host UID that container root maps to.
 * @return The host UID.
 */
uid_t UserNamespace::hostUid() const noexcept {
    return host_uid_;
}

/**
 * @name hostGid
 * @brief Return the host GID that container root maps to.
 * @return The host GID.
 */
gid_t UserNamespace::hostGid() const noexcept {
    return host_gid_;
}

/**
 * @name writeUidMap
 * @brief Write the uid_map file for the target process.
 * @param pid Target process ID.
 * @param container_uid The UID inside the container.
 * @param host_uid The UID on the host.
 * @param range The number of UIDs to map.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::writeUidMap(pid_t pid, uid_t container_uid, uid_t host_uid, int range) {
    std::string path = "/proc/" + std::to_string(pid) + "/uid_map";
    std::string mapping = std::to_string(container_uid) + " "
                        + std::to_string(host_uid) + " "
                        + std::to_string(range) + "\n";

    std::ofstream file(path);
    if (!file.is_open()) {
        throw CoffinException("failed to open " + path + ": " + std::strerror(errno));
    }
    // The kernel reports a refused mapping only when the data is written.
    file << mapping << std::flush;
    if (!file.good()) {
        throw CoffinException("failed to write uid_map: " + std::string(std::strerror(errno)));
    }
}

/**
 * @name writeGidMap
 * @brief Write the gid_map file for the target process.
 * @param pid Target process ID.
 * @param container_gid The GID inside the container.
 * @param host_gid The GID on the host.
 * @param range The number of GIDs to map.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::writeGidMap(pid_t pid, gid_t container_gid, gid_t host_gid, int range) {
    std::string path = "/proc/" + std::to_string(pid) + "/gid_map";
    std::string mapping = std::to_string(container_gid) + " "
                        + std::to_string(host_gid) + " "
                        + std::to_string(range) + "\n";

    std::ofstream file(path);
    if (!file.is_open()) {
        throw CoffinException("failed to open " + path + ": " + std::strerror(errno));
    }
    // The kernel reports a refused mapping only when the data is written.
    file << mapping << std::flush;
    if (!file.good()) {
        throw CoffinException("failed to write gid_map: " + std::string(std::strerror(errno)));
    }
}

/**
 * @name denySetgroups
 * @brief Write "deny" to /proc/<pid>/setgroups.
 * @param pid Target process ID.
 * @throws coffin::CoffinException on write failure.
 */
void UserNamespace::denySetgroups(pid_t pid) {
    std::string path = "/proc/" + std::to_string(pid) + "/setgroups";
    std::ofstream file(path);
    if (!file.is_open()) {
        // setgroups file may not exist on older kernels; this is non-fatal.
        return;
    }
    file << "deny" << std::flush;
    if (!file.good()) {
        throw CoffinException("failed to write setgroups deny: " + std::string(std::strerror(errno)));
    }
}

} // namespace coffin::ns

#endif // __linux__
