/**
 * @file unit_Bundle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/oci/Bundle.h"

#include <gtest/gtest.h>

#include <filesystem>
#include <fstream>
#include <string>

namespace {

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    /**
     * @name TempBundleDir
     * @brief Create a temporary bundle directory with optional config.json and rootfs.
     * @param create_config Whether to create config.json.
     * @param create_rootfs Whether to create rootfs directory.
     */
    TempBundleDir(bool create_config, bool create_rootfs)
        : path_(std::filesystem::temp_directory_path() / ("coffin_test_bundle_" + std::to_string(counter_++))) {
        std::filesystem::create_directories(path_);
        if (create_config) {
            std::ofstream(path_ / "config.json") << "{}";
        }
        if (create_rootfs) {
            std::filesystem::create_directories(path_ / "rootfs");
        }
    }

    ~TempBundleDir() { std::filesystem::remove_all(path_); }

    TempBundleDir(const TempBundleDir&) = delete;
    TempBundleDir& operator=(const TempBundleDir&) = delete;
    TempBundleDir(TempBundleDir&&) = delete;
    TempBundleDir& operator=(TempBundleDir&&) = delete;

    [[nodiscard]] const std::filesystem::path& path() const noexcept { return path_; }

private:
    std::filesystem::path path_;
    static inline int counter_ = 0;
};

}  // anonymous namespace

/**
 * @name unit_Bundle_ValidBundle
 * @brief Verify that a valid bundle directory is parsed correctly.
 */
TEST(BundleTest, unit_Bundle_ValidBundle) {
    TempBundleDir const dir(true, true);
    coffin::oci::Bundle const bundle(dir.path());

    EXPECT_EQ(bundle.path(), std::filesystem::absolute(dir.path()));
    EXPECT_EQ(bundle.rootfsPath(), std::filesystem::absolute(dir.path()) / "rootfs");
    EXPECT_EQ(bundle.configPath(), std::filesystem::absolute(dir.path()) / "config.json");
}

/**
 * @name unit_Bundle_NonexistentDirectory
 * @brief Verify that a nonexistent directory throws CoffinException.
 */
TEST(BundleTest, unit_Bundle_NonexistentDirectory) {
    EXPECT_THROW(const coffin::oci::Bundle bundle("/tmp/coffin_nonexistent_bundle_dir_12345"), coffin::CoffinException);
}

/**
 * @name unit_Bundle_MissingConfig
 * @brief Verify that a bundle without config.json throws CoffinException.
 */
TEST(BundleTest, unit_Bundle_MissingConfig) {
    TempBundleDir const dir(false, true);
    EXPECT_THROW(const coffin::oci::Bundle bundle(dir.path()), coffin::CoffinException);
}

/**
 * @name unit_Bundle_MissingRootfs
 * @brief Verify that a bundle without rootfs throws CoffinException.
 */
TEST(BundleTest, unit_Bundle_MissingRootfs) {
    TempBundleDir const dir(true, false);
    EXPECT_THROW(const coffin::oci::Bundle bundle(dir.path()), coffin::CoffinException);
}

/**
 * @name unit_Bundle_NotADirectory
 * @brief Verify that a file (not a directory) throws CoffinException.
 */
TEST(BundleTest, unit_Bundle_NotADirectory) {
    auto file_path = std::filesystem::temp_directory_path() / "coffin_test_file_not_dir";
    std::ofstream(file_path) << "not a directory";
    EXPECT_THROW(const coffin::oci::Bundle bundle(file_path), coffin::CoffinException);
    std::filesystem::remove(file_path);
}
