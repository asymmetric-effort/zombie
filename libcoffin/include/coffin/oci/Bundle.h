/**
 * @file Bundle.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief OCI bundle parser for libcoffin.
 */

#ifndef COFFIN_OCI_BUNDLE_H
#define COFFIN_OCI_BUNDLE_H

#include <filesystem>
#include <string>

namespace coffin::oci {

/**
 * @name Bundle
 * @brief Parses and validates an OCI bundle directory.
 *
 * An OCI bundle consists of a directory containing a config.json file
 * and a rootfs directory. This class validates the bundle structure
 * and provides access to its components.
 */
class Bundle {
public:
    /**
     * @name Bundle
     * @brief Construct a Bundle from the given directory path.
     * @param bundle_path Path to the OCI bundle directory.
     * @throws coffin::CoffinException if the bundle is invalid.
     */
    explicit Bundle(const std::filesystem::path& bundle_path);

    /**
     * @name ~Bundle
     * @brief Default destructor (Rule of Zero).
     */
    ~Bundle() = default;

    Bundle(const Bundle&) = default;
    Bundle& operator=(const Bundle&) = default;
    Bundle(Bundle&&) = default;
    Bundle& operator=(Bundle&&) = default;

    /**
     * @name path
     * @brief Return the absolute path to the bundle directory.
     * @return Absolute path to the bundle directory.
     */
    [[nodiscard]] const std::filesystem::path& path() const noexcept;

    /**
     * @name rootfsPath
     * @brief Return the absolute path to the rootfs directory.
     * @return Absolute path to the rootfs directory.
     */
    [[nodiscard]] std::filesystem::path rootfsPath() const;

    /**
     * @name configPath
     * @brief Return the absolute path to the config.json file.
     * @return Absolute path to the config.json file.
     */
    [[nodiscard]] std::filesystem::path configPath() const;

private:
    /**
     * @name validate
     * @brief Validate that the bundle directory structure is correct.
     * @throws coffin::CoffinException if validation fails.
     */
    void validate() const;

    std::filesystem::path bundle_path_;  ///< Absolute path to the bundle directory.
};

}  // namespace coffin::oci

#endif  // COFFIN_OCI_BUNDLE_H
