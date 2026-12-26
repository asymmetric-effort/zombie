/**
 * @file unit_Bundle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/oci/Bundle.h"
#include "coffin/test/TempBundle.h"

#include <gtest/gtest.h>

#include <filesystem>
#include <fstream>

/**
 * @name unit_Bundle_ValidBundle
 * @brief Verify that a valid bundle directory is parsed correctly.
 */
TEST(BundleTest, unit_Bundle_ValidBundle) {
    coffin::test::TempBundle const dir;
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
    coffin::test::TempBundle const dir;
    std::filesystem::remove(dir.path() / "config.json");
    EXPECT_THROW(const coffin::oci::Bundle bundle(dir.path()), coffin::CoffinException);
}

/**
 * @name unit_Bundle_MissingRootfs
 * @brief Verify that a bundle without rootfs throws CoffinException.
 */
TEST(BundleTest, unit_Bundle_MissingRootfs) {
    coffin::test::TempBundle const dir;
    std::filesystem::remove_all(dir.rootfs());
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
