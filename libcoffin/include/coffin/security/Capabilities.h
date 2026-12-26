/**
 * @file Capabilities.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Linux capability dropping and no_new_privs for containers.
 */

#ifndef COFFIN_SECURITY_CAPABILITIES_H
#define COFFIN_SECURITY_CAPABILITIES_H

#ifdef __linux__

namespace coffin::security {

/**
 * @name Capabilities
 * @brief Drops all Linux capabilities and sets PR_SET_NO_NEW_PRIVS.
 *
 * Used to restrict a container process's privilege level. All bounding
 * set capabilities are dropped, and PR_SET_NO_NEW_PRIVS is set via
 * prctl() to prevent privilege escalation through execve.
 *
 * This should be applied before the seccomp filter, as seccomp must
 * be the last security measure.
 */
class Capabilities {
public:
    /**
     * @name Capabilities
     * @brief Default constructor.
     */
    Capabilities() = default;

    /**
     * @name ~Capabilities
     * @brief Default destructor.
     */
    ~Capabilities() = default;

    Capabilities(const Capabilities&) = default;
    Capabilities& operator=(const Capabilities&) = default;
    Capabilities(Capabilities&&) = default;
    Capabilities& operator=(Capabilities&&) = default;

    /**
     * @name dropAll
     * @brief Drop all capabilities from the bounding set.
     *
     * Iterates over all known capabilities (0 through the last known
     * capability) and drops each one using prctl(PR_CAPBSET_DROP).
     * Failures on individual capabilities are tolerated (the capability
     * may not exist on this kernel), but unexpected errors are reported.
     *
     * @return True if all capabilities were dropped (or were already absent),
     *         false if a critical error occurred.
     */
    static bool dropAll();

    /**
     * @name setNoNewPrivs
     * @brief Set the PR_SET_NO_NEW_PRIVS bit via prctl().
     *
     * Once set, execve() will not grant new privileges (e.g. setuid
     * binaries will not gain elevated privileges).
     *
     * @return True on success, false on failure.
     */
    static bool setNoNewPrivs();

    /**
     * @name apply
     * @brief Drop all capabilities and set no_new_privs in one call.
     *
     * Convenience method that calls dropAll() then setNoNewPrivs().
     *
     * @throws coffin::CoffinException if either operation fails critically.
     */
    static void apply();

    /**
     * @name isNoNewPrivsSet
     * @brief Check whether PR_SET_NO_NEW_PRIVS is currently set.
     * @return True if no_new_privs is set for the current process.
     */
    [[nodiscard]] static bool isNoNewPrivsSet();

    /**
     * @name lastCapability
     * @brief Return the highest capability number known to the kernel.
     * @return Last valid capability number, or -1 if unknown.
     */
    [[nodiscard]] static int lastCapability();
};

}  // namespace coffin::security

#endif  // __linux__
#endif  // COFFIN_SECURITY_CAPABILITIES_H
