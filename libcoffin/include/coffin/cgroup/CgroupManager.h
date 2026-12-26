/**
 * @file CgroupManager.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Cgroup v2 resource limit management for containers.
 */

#ifndef COFFIN_CGROUP_CGROUPMANAGER_H
#define COFFIN_CGROUP_CGROUPMANAGER_H

#ifdef __linux__

#include <cstdint>
#include <filesystem>
#include <string>

namespace coffin::cgroup {

/**
 * @name CpuStats
 * @brief CPU usage statistics read from cpu.stat.
 */
struct CpuStats {
    /// @name usage_usec
    /// @brief Total CPU usage in microseconds.
    std::uint64_t usage_usec = 0;
    /// @name user_usec
    /// @brief User-space CPU usage in microseconds.
    std::uint64_t user_usec = 0;
    /// @name system_usec
    /// @brief Kernel-space CPU usage in microseconds.
    std::uint64_t system_usec = 0;
};

/// @brief Default period of a CPU limit in microseconds, as in the kernel.
inline constexpr std::uint64_t kDefaultCpuPeriodUsec = 100000;

/**
 * @name CpuLimit
 * @brief The CPU time that a container can use in each period.
 */
struct CpuLimit {
    /// @name quota_usec
    /// @brief CPU time in microseconds.
    std::uint64_t quota_usec = 0;
    /// @name period_usec
    /// @brief Length of the period in microseconds.
    std::uint64_t period_usec = kDefaultCpuPeriodUsec;
};

/**
 * @name CgroupManager
 * @brief Manages a cgroup v2 subtree for a single container.
 *
 * Creates a cgroup directory under the unified cgroup v2 hierarchy,
 * sets memory and CPU limits, and reads current usage. RAII cleanup
 * removes the cgroup directory on destruction.
 *
 * If cgroup v2 is not available (e.g. in Docker without delegation),
 * operations fail gracefully and the manager reports itself as unavailable.
 */
class CgroupManager {
public:
    /**
     * @name CgroupManager
     * @brief Construct a CgroupManager for the given container ID.
     * @param container_id Unique container identifier used as the cgroup name.
     */
    explicit CgroupManager(std::string container_id);

    /**
     * @name ~CgroupManager
     * @brief Destructor. Removes the cgroup directory if it was created.
     */
    ~CgroupManager();

    /// @name CgroupManager
    /// @brief Not copyable, because it removes its cgroup at the end.
    CgroupManager(const CgroupManager&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it removes its cgroup at the end.
    CgroupManager& operator=(const CgroupManager&) = delete;

    /**
     * @name CgroupManager
     * @brief Take the cgroup of another manager.
     * @param other The manager that gives its cgroup away.
     */
    CgroupManager(CgroupManager&& other) noexcept;

    /**
     * @name operator=
     * @brief Remove the own cgroup and take the one of another manager.
     * @param other The manager that gives its cgroup away.
     * @return This manager.
     */
    CgroupManager& operator=(CgroupManager&& other) noexcept;

    /**
     * @name setup
     * @brief Create the cgroup directory and verify cgroup v2 availability.
     * @return True if the cgroup was created successfully, false if cgroup v2
     *         is not available or permissions are insufficient.
     */
    bool setup();

    /**
     * @name isAvailable
     * @brief Check whether cgroup v2 is available and the cgroup was created.
     * @return True if the cgroup is active and usable.
     */
    [[nodiscard]] bool isAvailable() const noexcept;

    /**
     * @name setMemoryLimit
     * @brief Set the memory limit (memory.max) in bytes.
     * @param bytes Maximum memory in bytes. Use 0 for "max" (unlimited).
     * @return True if the limit was set, false on failure.
     */
    [[nodiscard]] bool setMemoryLimit(std::uint64_t bytes) const;

    /**
     * @name setCpuLimit
     * @brief Set the CPU bandwidth limit (cpu.max).
     * @param limit The limit to set.
     * @return True if the limit was set, false on failure.
     */
    [[nodiscard]] bool setCpuLimit(const CpuLimit& limit) const;

    /**
     * @name memoryUsage
     * @brief Read current memory usage (memory.current) in bytes.
     * @return Current memory usage, or 0 if unavailable.
     */
    [[nodiscard]] std::uint64_t memoryUsage() const;

    /**
     * @name cpuStats
     * @brief Read current CPU statistics from cpu.stat.
     * @return CpuStats structure with usage values, or zeroed if unavailable.
     */
    [[nodiscard]] CpuStats cpuStats() const;

    /**
     * @name cgroupPath
     * @brief Return the filesystem path of the cgroup directory.
     * @return Path to the cgroup directory.
     */
    [[nodiscard]] const std::filesystem::path& cgroupPath() const noexcept;

    /**
     * @name isCgroupV2Available
     * @brief Static check for cgroup v2 availability on the system.
     * @return True if /sys/fs/cgroup is a cgroup2 filesystem.
     */
    [[nodiscard]] static bool isCgroupV2Available();

private:
    /**
     * @name writeFile
     * @brief Write a string to a file within the cgroup directory.
     * @param filename Name of the cgroup control file.
     * @param value Value to write.
     * @return True on success, false on failure.
     */
    [[nodiscard]] bool writeFile(const std::filesystem::path& filename, const std::string& value) const;

    /**
     * @name enableControllers
     * @brief Enable memory and cpu controllers on a cgroup's subtree_control.
     * @param path The cgroup directory.
     */
    static void enableControllers(const std::filesystem::path& path);

    /**
     * @name readFile
     * @brief Read the contents of a file within the cgroup directory.
     * @param filename Name of the cgroup control file.
     * @return File contents, or empty string on failure.
     */
    [[nodiscard]] std::string readFile(const std::string& filename) const;

    /// @name container_id_
    /// @brief Container identifier.
    std::string container_id_;
    /// @name cgroup_path_
    /// @brief Path to the cgroup directory.
    std::filesystem::path cgroup_path_;
    /// @name available_
    /// @brief Whether the cgroup is active.
    bool available_ = false;
    /// @name created_
    /// @brief Whether we created the directory (for cleanup).
    bool created_ = false;
};

}  // namespace coffin::cgroup

#endif  // __linux__
#endif  // COFFIN_CGROUP_CGROUPMANAGER_H
