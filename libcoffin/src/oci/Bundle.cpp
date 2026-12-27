/**
 * @file Bundle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief OCI bundle parser implementation.
 */

#include "coffin/oci/Bundle.h"

#include "coffin/common/exceptions/CoffinException.h"

#include <filesystem>

namespace coffin::oci {

/**
 * @name Bundle
 * @brief Construct a Bundle from the given directory path.
 * @param bundle_path Path to the OCI bundle directory.
 * @throws coffin::CoffinException if the bundle is invalid.
 */
Bundle::Bundle(const std::filesystem::path& bundle_path) : bundle_path_(std::filesystem::absolute(bundle_path)) {
    validate();
}

/**
 * @name path
 * @brief Return the absolute path to the bundle directory.
 * @return Absolute path to the bundle directory.
 */
const std::filesystem::path& Bundle::path() const noexcept { return bundle_path_; }

/**
 * @name rootfsPath
 * @brief Return the absolute path to the rootfs directory.
 * @return Absolute path to the rootfs directory.
 */
std::filesystem::path Bundle::rootfsPath() const { return bundle_path_ / "rootfs"; }

/**
 * @name configPath
 * @brief Return the absolute path to the config.json file.
 * @return Absolute path to the config.json file.
 */
std::filesystem::path Bundle::configPath() const { return bundle_path_ / "config.json"; }

/**
 * @name validate
 * @brief Validate that the bundle directory structure is correct.
 * @throws coffin::CoffinException if validation fails.
 */
void Bundle::validate() const {
    if (!std::filesystem::exists(bundle_path_)) {
        throw CoffinException("bundle directory does not exist: " + bundle_path_.string());
    }
    if (!std::filesystem::is_directory(bundle_path_)) {
        throw CoffinException("bundle path is not a directory: " + bundle_path_.string());
    }
    if (!std::filesystem::exists(configPath())) {
        throw CoffinException("config.json not found in bundle: " + bundle_path_.string());
    }
    if (!std::filesystem::exists(rootfsPath())) {
        throw CoffinException("rootfs not found in bundle: " + bundle_path_.string());
    }
    if (!std::filesystem::is_directory(rootfsPath())) {
        throw CoffinException("rootfs is not a directory in bundle: " + bundle_path_.string());
    }
}

}  // namespace coffin::oci
