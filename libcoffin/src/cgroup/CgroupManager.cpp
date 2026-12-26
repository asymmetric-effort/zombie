/**
 * @file CgroupManager.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Cgroup v2 resource limit management implementation.
 */

#include <cstdint>
#include <filesystem>
#include <ios>
#include <ostream>
#include <string>
#include <system_error>
#ifdef __linux__

#include "coffin/cgroup/CgroupManager.h"

#include <cerrno>
#include <cstring>
#include <fstream>
#include <linux/magic.h>
#include <sstream>
#include <sys/stat.h>
#include <sys/statfs.h>
#include <sys/types.h>
#include <utility>

namespace coffin::cgroup {

namespace {

/// @brief Base path for the unified cgroup v2 hierarchy.
constexpr const char* kCgroupBase = "/sys/fs/cgroup";

/// @brief Path of the parent of the cgroups of all containers.
constexpr const char* kCoffinParent = "/sys/fs/cgroup/coffin";

/// @brief Mode of a new cgroup directory.
constexpr mode_t kDirectoryMode = 0755;

}  // namespace

/**
 * @name CgroupManager
 * @brief Construct a CgroupManager for the given container ID.
 * @param container_id Unique container identifier used as the cgroup name.
 */
CgroupManager::CgroupManager(std::string container_id)
    : container_id_(std::move(container_id)), cgroup_path_(std::filesystem::path(kCoffinParent) / container_id_) {}

/**
 * @name ~CgroupManager
 * @brief Destructor. Removes the cgroup directory if it was created.
 */
CgroupManager::~CgroupManager() {
    if (created_ && std::filesystem::exists(cgroup_path_)) {
        // Remove the cgroup directory. This requires the cgroup to have no
        // processes. Errors are silently ignored during destruction.
        std::error_code error;
        std::filesystem::remove(cgroup_path_, error);
    }
}

/**
 * @name CgroupManager (move constructor)
 * @brief Move constructor.
 * @param other Source CgroupManager.
 */
CgroupManager::CgroupManager(CgroupManager&& other) noexcept
    : container_id_(std::move(other.container_id_)),
      cgroup_path_(std::move(other.cgroup_path_)),
      available_(other.available_),
      created_(other.created_) {
    other.available_ = false;
    other.created_ = false;
}

/**
 * @name operator= (move assignment)
 * @brief Move assignment operator.
 * @param other Source CgroupManager.
 * @return Reference to this.
 */
CgroupManager& CgroupManager::operator=(CgroupManager&& other) noexcept {
    if (this != &other) {
        // Clean up current cgroup if we created it.
        if (created_ && std::filesystem::exists(cgroup_path_)) {
            std::error_code error;
            std::filesystem::remove(cgroup_path_, error);
        }
        container_id_ = std::move(other.container_id_);
        cgroup_path_ = std::move(other.cgroup_path_);
        available_ = other.available_;
        created_ = other.created_;
        other.available_ = false;
        other.created_ = false;
    }
    return *this;
}

/**
 * @name setup
 * @brief Create the cgroup directory and verify cgroup v2 availability.
 * @return True if the cgroup was created successfully, false if cgroup v2
 *         is not available or permissions are insufficient.
 */
bool CgroupManager::setup() {
    if (!isCgroupV2Available()) {
        return false;
    }

    // Enable memory and cpu controllers at the root level so child
    // cgroups inherit them.  Errors are tolerated (controllers may
    // already be enabled or the file may be read-only).
    enableControllers(kCgroupBase);

    // Create the coffin parent directory if it does not exist.
    std::filesystem::path const parent = kCoffinParent;
    if (!std::filesystem::exists(parent)) {
        if (::mkdir(parent.c_str(), kDirectoryMode) != 0) {
            if (errno != EEXIST) {
                return false;
            }
        }
    }

    // Enable controllers on the coffin parent so the container cgroup
    // gets memory.max, cpu.max, etc.
    enableControllers(parent);

    // Create the container-specific cgroup directory.
    if (::mkdir(cgroup_path_.c_str(), kDirectoryMode) != 0) {
        if (errno != EEXIST) {
            return false;
        }
        // Directory already exists; we did not create it.
    } else {
        created_ = true;
    }

    available_ = true;
    return true;
}

/**
 * @name enableControllers
 * @brief Enable memory and cpu controllers on a cgroup's subtree_control.
 * @param path The cgroup directory to enable controllers on.
 */
void CgroupManager::enableControllers(const std::filesystem::path& path) {
    auto ctrl = path / "cgroup.subtree_control";
    std::ofstream ofs(ctrl, std::ios::out);
    if (ofs.is_open()) {
        ofs << "+memory +cpu";
    }
    // Errors are silently ignored — controllers may already be enabled
    // or we may lack permission.
}

/**
 * @name isAvailable
 * @brief Check whether cgroup v2 is available and the cgroup was created.
 * @return True if the cgroup is active and usable.
 */
bool CgroupManager::isAvailable() const noexcept { return available_; }

/**
 * @name setMemoryLimit
 * @brief Set the memory limit (memory.max) in bytes.
 * @param bytes Maximum memory in bytes. Use 0 for "max" (unlimited).
 * @return True if the limit was set, false on failure.
 */
bool CgroupManager::setMemoryLimit(std::uint64_t bytes) const {
    if (!available_) {
        return false;
    }
    std::string const value = (bytes == 0) ? "max" : std::to_string(bytes);
    return writeFile("memory.max", value);
}

/**
 * @name setCpuLimit
 * @brief Set the CPU bandwidth limit (cpu.max).
 * @param limit The limit to set.
 * @return True if the limit was set, false on failure.
 */
bool CgroupManager::setCpuLimit(const CpuLimit& limit) const {
    if (!available_) {
        return false;
    }
    std::string const value = std::to_string(limit.quota_usec) + " " + std::to_string(limit.period_usec);
    return writeFile("cpu.max", value);
}

/**
 * @name memoryUsage
 * @brief Read current memory usage (memory.current) in bytes.
 * @return Current memory usage, or 0 if unavailable.
 */
std::uint64_t CgroupManager::memoryUsage() const {
    if (!available_) {
        return 0;
    }
    std::string const content = readFile("memory.current");
    if (content.empty()) {
        return 0;
    }
    try {
        return std::stoull(content);
    } catch (...) {
        return 0;
    }
}

/**
 * @name cpuStats
 * @brief Read current CPU statistics from cpu.stat.
 * @return CpuStats structure with usage values, or zeroed if unavailable.
 */
CpuStats CgroupManager::cpuStats() const {
    CpuStats stats;
    if (!available_) {
        return stats;
    }
    std::string const content = readFile("cpu.stat");
    if (content.empty()) {
        return stats;
    }
    std::istringstream stream(content);
    std::string key;
    std::uint64_t value = 0;
    while (stream >> key >> value) {
        if (key == "usage_usec") {
            stats.usage_usec = value;
        } else if (key == "user_usec") {
            stats.user_usec = value;
        } else if (key == "system_usec") {
            stats.system_usec = value;
        }
    }
    return stats;
}

/**
 * @name cgroupPath
 * @brief Return the filesystem path of the cgroup directory.
 * @return Path to the cgroup directory.
 */
const std::filesystem::path& CgroupManager::cgroupPath() const noexcept { return cgroup_path_; }

/**
 * @name isCgroupV2Available
 * @brief Static check for cgroup v2 availability on the system.
 * @return True if /sys/fs/cgroup is a cgroup2 filesystem.
 */
bool CgroupManager::isCgroupV2Available() {
    struct statfs buf{};
    if (::statfs(kCgroupBase, &buf) != 0) {
        return false;
    }
    return buf.f_type == CGROUP2_SUPER_MAGIC;
}

/**
 * @name writeFile
 * @brief Write a string to a file within the cgroup directory.
 * @param filename Name of the cgroup control file.
 * @param value Value to write.
 * @return True on success, false on failure.
 */
bool CgroupManager::writeFile(const std::filesystem::path& filename, const std::string& value) const {
    auto path = cgroup_path_ / filename;
    std::ofstream file(path);
    if (!file.is_open()) {
        return false;
    }
    // The kernel reports a refused limit only when the data is written.
    file << value << std::flush;
    return file.good();
}

/**
 * @name readFile
 * @brief Read the contents of a file within the cgroup directory.
 * @param filename Name of the cgroup control file.
 * @return File contents, or empty string on failure.
 */
std::string CgroupManager::readFile(const std::string& filename) const {
    auto path = cgroup_path_ / filename;
    std::ifstream file(path);
    if (!file.is_open()) {
        return {};
    }
    std::string content;
    std::getline(file, content);
    // For multi-line files like cpu.stat, read all lines.
    if (filename == "cpu.stat") {
        std::string line;
        while (std::getline(file, line)) {
            content += "\n" + line;
        }
    }
    return content;
}

}  // namespace coffin::cgroup

#endif  // __linux__
