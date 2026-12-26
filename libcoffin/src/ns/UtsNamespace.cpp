/**
 * @file UtsNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief UTS namespace isolation for containers (hostname).
 */

#include <string>
#ifdef __linux__

#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/UtsNamespace.h"

#include <cerrno>
#include <sched.h>
#include <unistd.h>
#include <utility>

namespace coffin::ns {

/**
 * @name UtsNamespace
 * @brief Construct without a change of the hostname.
 */
UtsNamespace::UtsNamespace() = default;

/**
 * @name UtsNamespace
 * @brief Construct with an optional hostname to set after namespace creation.
 * @param hostname The hostname to assign inside the container.
 */
UtsNamespace::UtsNamespace(std::string hostname) : hostname_(std::move(hostname)) {}

/**
 * @name setup
 * @brief Create the UTS namespace and optionally set the hostname.
 * @throws coffin::CoffinException on failure.
 */
void UtsNamespace::setup() {
    if (::unshare(CLONE_NEWUTS) != 0) {
        throw SystemException("unshare(CLONE_NEWUTS) failed", errno);
    }

    if (!hostname_.empty()) {
        if (::sethostname(hostname_.c_str(), hostname_.size()) != 0) {
            throw SystemException("sethostname failed", errno);
        }
    }

    is_set_up_ = true;
}

/**
 * @name hostname
 * @brief Return the configured hostname.
 * @return Const reference to the hostname string.
 */
const std::string& UtsNamespace::hostname() const noexcept { return hostname_; }

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the UTS namespace has been set up.
 */
bool UtsNamespace::isSetUp() const noexcept { return is_set_up_; }

}  // namespace coffin::ns

#endif  // __linux__
