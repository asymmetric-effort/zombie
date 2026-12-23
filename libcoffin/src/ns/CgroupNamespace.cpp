/**
 * @file CgroupNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Cgroup namespace isolation for containers.
 */

#ifdef __linux__

#include "coffin/ns/CgroupNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
#include <sched.h>

namespace coffin::ns {

/**
 * @name setup
 * @brief Create the cgroup namespace via unshare(CLONE_NEWCGROUP).
 * @throws coffin::CoffinException on failure.
 */
void CgroupNamespace::setup() {
    if (::unshare(CLONE_NEWCGROUP) != 0) {
        throw CoffinException("unshare(CLONE_NEWCGROUP) failed: "
                            + std::string(std::strerror(errno)));
    }
    is_set_up_ = true;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the cgroup namespace has been set up.
 */
bool CgroupNamespace::isSetUp() const noexcept {
    return is_set_up_;
}

} // namespace coffin::ns

#endif // __linux__
