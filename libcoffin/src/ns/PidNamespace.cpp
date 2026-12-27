/**
 * @file PidNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief PID namespace isolation for containers.
 */

#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/PidNamespace.h"

#include <cerrno>
#include <sched.h>

namespace coffin::ns {

/**
 * @name setup
 * @brief Create the PID namespace via unshare(CLONE_NEWPID).
 * @throws coffin::CoffinException on failure.
 */
void PidNamespace::setup() {
    if (::unshare(CLONE_NEWPID) != 0) {
        throw SystemException("unshare(CLONE_NEWPID) failed", errno);
    }
    is_set_up_ = true;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the PID namespace has been set up.
 */
bool PidNamespace::isSetUp() const noexcept { return is_set_up_; }

}  // namespace coffin::ns

#endif  // __linux__
