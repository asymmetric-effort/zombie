/**
 * @file UtsNamespace.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief UTS namespace isolation for containers (hostname).
 */

#ifdef __linux__

#include "coffin/ns/UtsNamespace.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
#include <sched.h>
#include <unistd.h>
#include <utility>

namespace coffin::ns {

/**
 * @name UtsNamespace
 * @brief Construct with an optional hostname to set after namespace creation.
 * @param hostname The hostname to assign inside the container.
 */
UtsNamespace::UtsNamespace(std::string hostname)
    : hostname_(std::move(hostname)) {}

/**
 * @name setup
 * @brief Create the UTS namespace and optionally set the hostname.
 * @throws coffin::CoffinException on failure.
 */
void UtsNamespace::setup() {
    if (::unshare(CLONE_NEWUTS) != 0) {
        throw CoffinException("unshare(CLONE_NEWUTS) failed: "
                            + std::string(std::strerror(errno)));
    }

    if (!hostname_.empty()) {
        if (::sethostname(hostname_.c_str(),
                          static_cast<size_t>(hostname_.size())) != 0) {
            throw CoffinException("sethostname failed: "
                                + std::string(std::strerror(errno)));
        }
    }

    is_set_up_ = true;
}

/**
 * @name hostname
 * @brief Return the configured hostname.
 * @return Const reference to the hostname string.
 */
const std::string& UtsNamespace::hostname() const noexcept {
    return hostname_;
}

/**
 * @name isSetUp
 * @brief Check whether setup() has been successfully called.
 * @return True if the UTS namespace has been set up.
 */
bool UtsNamespace::isSetUp() const noexcept {
    return is_set_up_;
}

} // namespace coffin::ns

#endif // __linux__
