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
     * @name PidNamespace
     * @brief Default constructor.
     */
    PidNamespace() = default;

    /**
     * @name ~PidNamespace
     * @brief Default destructor.
     */
    ~PidNamespace() = default;

    PidNamespace(const PidNamespace&) = delete;
    PidNamespace& operator=(const PidNamespace&) = delete;
    PidNamespace(PidNamespace&&) = default;
    PidNamespace& operator=(PidNamespace&&) = default;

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
    bool is_set_up_ = false;  ///< Whether setup() has been called.
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_PIDNAMESPACE_H
