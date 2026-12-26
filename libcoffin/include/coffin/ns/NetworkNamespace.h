/**
 * @file NetworkNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Network namespace isolation for containers.
 */

#ifndef COFFIN_NS_NETWORKNAMESPACE_H
#define COFFIN_NS_NETWORKNAMESPACE_H

#ifdef __linux__

namespace coffin::ns {

/**
 * @name NetworkNamespace
 * @brief Creates a network namespace for container isolation.
 *
 * Uses CLONE_NEWNET to give the container its own network stack,
 * including network devices, IP addresses, routing tables, and
 * firewall rules.
 */
class NetworkNamespace {
public:
    /**
     * @name setup
     * @brief Create the network namespace via unshare(CLONE_NEWNET).
     * @throws coffin::CoffinException on failure.
     */
    void setup();

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the network namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

private:
    /// @name is_set_up_
    /// @brief Whether setup() has been called.
    bool is_set_up_ = false;
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_NETWORKNAMESPACE_H
