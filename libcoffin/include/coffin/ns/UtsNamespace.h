/**
 * @file UtsNamespace.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief UTS namespace isolation for containers (hostname).
 */

#ifndef COFFIN_NS_UTSNAMESPACE_H
#define COFFIN_NS_UTSNAMESPACE_H

#ifdef __linux__

#include <string>

namespace coffin::ns {

/**
 * @name UtsNamespace
 * @brief Creates a UTS namespace and optionally sets a hostname.
 *
 * Uses CLONE_NEWUTS to give the container its own hostname and
 * domain name.
 */
class UtsNamespace {
public:
    /**
     * @name UtsNamespace
     * @brief Construct without a change of the hostname.
     */
    UtsNamespace() = default;

    /**
     * @name UtsNamespace
     * @brief Construct with an optional hostname to set after namespace creation.
     * @param hostname The hostname to assign inside the container. Empty string means no change.
     */
    explicit UtsNamespace(std::string hostname);

    /**
     * @name ~UtsNamespace
     * @brief Default destructor.
     */
    ~UtsNamespace() = default;

    UtsNamespace(const UtsNamespace&) = delete;
    UtsNamespace& operator=(const UtsNamespace&) = delete;
    UtsNamespace(UtsNamespace&&) = default;
    UtsNamespace& operator=(UtsNamespace&&) = default;

    /**
     * @name setup
     * @brief Create the UTS namespace and optionally set the hostname.
     * @throws coffin::CoffinException on failure.
     */
    void setup();

    /**
     * @name hostname
     * @brief Return the configured hostname.
     * @return Const reference to the hostname string.
     */
    [[nodiscard]] const std::string& hostname() const noexcept;

    /**
     * @name isSetUp
     * @brief Check whether setup() has been successfully called.
     * @return True if the UTS namespace has been set up.
     */
    [[nodiscard]] bool isSetUp() const noexcept;

private:
    std::string hostname_;    ///< Hostname to set inside the namespace.
    bool is_set_up_ = false;  ///< Whether setup() has been called.
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_UTSNAMESPACE_H
