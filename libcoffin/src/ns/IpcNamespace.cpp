/**
 * @file IpcNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief IPC namespace isolation for containers.
 */

#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/IpcNamespace.h"

#include <cerrno>
#include <sched.h>

namespace coffin::ns {

/**
 * @name setup
 * @brief Create the IPC namespace via unshare(CLONE_NEWIPC).
 * @throws coffin::CoffinException on failure.
 */
void IpcNamespace::setup() {
    if (::unshare(CLONE_NEWIPC) != 0) {
        throw SystemException("unshare(CLONE_NEWIPC) failed", errno);
    }
    is_set_up_ = true;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the IPC namespace has been set up.
 */
bool IpcNamespace::isSetUp() const noexcept { return is_set_up_; }

}  // namespace coffin::ns

#endif  // __linux__
