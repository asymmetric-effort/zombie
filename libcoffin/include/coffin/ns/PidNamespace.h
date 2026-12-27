/**
 * @file PidNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief PID namespace isolation for containers.
 */

#ifndef COFFIN_NS_PIDNAMESPACE_H
#define COFFIN_NS_PIDNAMESPACE_H

#ifdef __linux__

namespace coffin::ns {

/**
 * @name PidNamespace
 * @brief Creates a PID namespace so the container process becomes PID 1.
 *
 * Uses CLONE_NEWPID with clone() or unshare(). The first process in
 * the new PID namespace sees itself as PID 1.
 */
class PidNamespace {
public:
    /**
     * @name setup
     * @brief Create the PID namespace via unshare(CLONE_NEWPID).
     *
     * After this call, the next fork() will place the child in a new
     * PID namespace where it is PID 1.
     *
     * @throws coffin::CoffinException on failure.
     */
    void setup();

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the PID namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

private:
    /// @name is_set_up_
    /// @brief Whether setup() has been called.
    bool is_set_up_ = false;
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_PIDNAMESPACE_H
