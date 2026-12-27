/**
 * @file NetworkNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Network namespace isolation for containers.
 */

#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/NetworkNamespace.h"

#include <cerrno>
#include <sched.h>

namespace coffin::ns {

/**
 * @name setup
 * @brief Create the network namespace via unshare(CLONE_NEWNET).
 * @throws coffin::CoffinException on failure.
 */
void NetworkNamespace::setup() {
    if (::unshare(CLONE_NEWNET) != 0) {
        throw SystemException("unshare(CLONE_NEWNET) failed", errno);
    }
    is_set_up_ = true;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the network namespace has been set up.
 */
bool NetworkNamespace::isSetUp() const noexcept { return is_set_up_; }

}  // namespace coffin::ns

#endif  // __linux__
