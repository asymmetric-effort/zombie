/**
 * @file CgroupNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Cgroup namespace isolation for containers.
 */

#ifndef COFFIN_NS_CGROUPNAMESPACE_H
#define COFFIN_NS_CGROUPNAMESPACE_H

#ifdef __linux__

namespace coffin::ns {

/**
 * @name CgroupNamespace
 * @brief Creates a cgroup namespace for container isolation.
 *
 * Uses CLONE_NEWCGROUP to virtualize the view of /proc/self/cgroup
 * and cgroup mounts inside the container.
 */
class CgroupNamespace {
public:
    /**
     * @name CgroupNamespace
     * @brief Default constructor.
     */
    CgroupNamespace() = default;

    /**
     * @name ~CgroupNamespace
     * @brief Default destructor.
     */
    ~CgroupNamespace() = default;

    CgroupNamespace(const CgroupNamespace&) = delete;
    CgroupNamespace& operator=(const CgroupNamespace&) = delete;
    CgroupNamespace(CgroupNamespace&&) = default;
    CgroupNamespace& operator=(CgroupNamespace&&) = default;

    /**
     * @name setup
     * @brief Create the cgroup namespace via unshare(CLONE_NEWCGROUP).
     * @throws coffin::CoffinException on failure.
     */
    void setup();

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the cgroup namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

private:
    bool is_set_up_ = false;  ///< Whether setup() has been called.
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_CGROUPNAMESPACE_H
