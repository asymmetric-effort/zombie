/**
 * @file Capabilities.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Linux capability dropping and no_new_privs implementation.
 */

#ifdef __linux__

#include "coffin/security/Capabilities.h"
#include "coffin/common/exceptions/CoffinException.h"

#include <cerrno>
#include <cstring>
#include <fstream>
#include <string>
#include <sys/prctl.h>

namespace coffin::security {

/**
 * @name dropAll
 * @brief Drop all capabilities from the bounding set.
 *
 * Iterates over all known capabilities and drops each one using
 * prctl(PR_CAPBSET_DROP). EINVAL indicates the capability number
 * is not valid on this kernel, which is not an error. EPERM is
 * tolerated in restricted environments (e.g. Docker without
 * CAP_SETPCAP).
 *
 * @return True if all capabilities were dropped (or were already absent),
 *         false if a critical error occurred.
 */
bool Capabilities::dropAll() {
    int last = lastCapability();
    if (last < 0) {
        // Cannot determine last capability; use a reasonable upper bound.
        last = 40;
    }

    for (int cap = 0; cap <= last; ++cap) {
        if (::prctl(PR_CAPBSET_DROP, cap, 0, 0, 0) != 0) {
            if (errno == EINVAL) {
                // Capability does not exist on this kernel; stop iteration.
                break;
            }
            if (errno == EPERM) {
                // Insufficient privileges to drop this capability;
                // tolerate in restricted environments.
                continue;
            }
            // Unexpected error.
            return false;
        }
    }
    return true;
}

/**
 * @name setNoNewPrivs
 * @brief Set the PR_SET_NO_NEW_PRIVS bit via prctl().
 *
 * Once set, execve() will not grant new privileges.
 *
 * @return True on success, false on failure.
 */
bool Capabilities::setNoNewPrivs() {
    if (::prctl(PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0) != 0) {
        return false;
    }
    return true;
}

/**
 * @name apply
 * @brief Drop all capabilities and set no_new_privs in one call.
 *
 * Convenience method that calls dropAll() then setNoNewPrivs().
 *
 * @throws coffin::CoffinException if either operation fails critically.
 */
void Capabilities::apply() {
    if (!dropAll()) {
        throw CoffinException("failed to drop all capabilities: "
                            + std::string(std::strerror(errno)));
    }
    if (!setNoNewPrivs()) {
        throw CoffinException("failed to set PR_SET_NO_NEW_PRIVS: "
                            + std::string(std::strerror(errno)));
    }
}

/**
 * @name isNoNewPrivsSet
 * @brief Check whether PR_SET_NO_NEW_PRIVS is currently set.
 * @return True if no_new_privs is set for the current process.
 */
bool Capabilities::isNoNewPrivsSet() {
    int result = ::prctl(PR_GET_NO_NEW_PRIVS, 0, 0, 0, 0);
    return result == 1;
}

/**
 * @name lastCapability
 * @brief Return the highest capability number known to the kernel.
 *
 * Reads /proc/sys/kernel/cap_last_cap to determine the highest
 * valid capability number.
 *
 * @return Last valid capability number, or -1 if unknown.
 */
int Capabilities::lastCapability() {
    std::ifstream file("/proc/sys/kernel/cap_last_cap");
    if (!file.is_open()) {
        return -1;
    }
    int last = -1;
    file >> last;
    return last;
}

} // namespace coffin::security

#endif // __linux__
