/**
 * @file e2e_OCIBundle.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for OCI bundle validation through the C interface.
 *
 * Tests the complete OCI bundle flow: creating valid bundles on disk,
 * creating containers through the C interface, and verifying that
 * invalid bundles (missing config.json, missing rootfs, non-directory)
 * are rejected with proper error codes.
 */

#include "coffin/coffin.h"
#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/oci/Bundle.h"

#include <filesystem>
#include <fstream>
#include <gtest/gtest.h>
#include <string>
#include <vector>

namespace {

/**
 * @name TempDir
 * @brief RAII helper that creates and cleans up a temporary directory.
 */
class TempDir {
public:
    explicit TempDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_oci_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
    }

    ~TempDir() { std::filesystem::remove_all(path_); }

    TempDir(const TempDir&) = delete;
    TempDir& operator=(const TempDir&) = delete;
    TempDir(TempDir&&) = delete;
    TempDir& operator=(TempDir&&) = delete;

    [[nodiscard]] const std::filesystem::path& path() const noexcept { return path_; }

private:
    std::filesystem::path path_;
};

}  // anonymous namespace

/**
 * @name E2eOCIBundleTest
 * @brief Test fixture for OCI bundle end-to-end tests.
 */
class E2eOCIBundleTest : public ::testing::Test {
protected:
    /**
     * @name TearDown
     * @brief Clean up containers.
     */
    void TearDown() override {
        for (const auto& id : created_ids_) {
            coffin_delete(id.c_str(), 1);
        }
    }

    /**
     * @name trackContainer
     * @brief Track a container ID for cleanup in TearDown.
     * @param id Container ID to track.
     */
    void trackContainer(const std::string& id) { created_ids_.push_back(id); }

private:
    std::vector<std::string> created_ids_;
};

/**
 * @name e2e_OCIBundle_ValidBundleCreateContainer
 * @brief Create a valid OCI bundle on disk and create a container through the C interface.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_ValidBundleCreateContainer) {
    TempDir const dir("valid");
    std::ofstream(dir.path() / "config.json") << R"({"ociVersion": "1.0.0"})";
    std::filesystem::create_directories(dir.path() / "rootfs");

    trackContainer("oci-valid-1");
    int const rc = coffin_create("oci-valid-1", dir.path().c_str());
    EXPECT_EQ(rc, COFFIN_OK);

    char buf[256] = {};
    ASSERT_EQ(coffin_state("oci-valid-1", buf, sizeof(buf)), COFFIN_OK);
    EXPECT_STREQ(buf, "created");
}

/**
 * @name e2e_OCIBundle_ValidBundlePaths
 * @brief Verify that Bundle exposes correct paths for a valid bundle.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_ValidBundlePaths) {
    TempDir const dir("paths");
    std::ofstream(dir.path() / "config.json") << "{}";
    std::filesystem::create_directories(dir.path() / "rootfs");

    coffin::oci::Bundle const bundle(dir.path());
    auto abs_path = std::filesystem::absolute(dir.path());
    EXPECT_EQ(bundle.path(), abs_path);
    EXPECT_EQ(bundle.rootfsPath(), abs_path / "rootfs");
    EXPECT_EQ(bundle.configPath(), abs_path / "config.json");
}

/**
 * @name e2e_OCIBundle_MissingConfigJson
 * @brief Verify that creating a container with a bundle missing config.json fails.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_MissingConfigJson) {
    TempDir const dir("no_config");
    std::filesystem::create_directories(dir.path() / "rootfs");
    // No config.json created.

    int const rc = coffin_create("oci-no-config", dir.path().c_str());
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_OCIBundle_MissingRootfs
 * @brief Verify that creating a container with a bundle missing rootfs fails.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_MissingRootfs) {
    TempDir const dir("no_rootfs");
    std::ofstream(dir.path() / "config.json") << "{}";
    // No rootfs directory created.

    int const rc = coffin_create("oci-no-rootfs", dir.path().c_str());
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_OCIBundle_NonDirectoryPath
 * @brief Verify that creating a container with a file (not directory) as bundle path fails.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_NonDirectoryPath) {
    auto file_path = std::filesystem::temp_directory_path() / "coffin_e2e_oci_file";
    std::ofstream(file_path) << "not a directory";

    int const rc = coffin_create("oci-not-dir", file_path.c_str());
    EXPECT_NE(rc, COFFIN_OK);

    std::filesystem::remove(file_path);
}

/**
 * @name e2e_OCIBundle_NonexistentBundlePath
 * @brief Verify that creating a container with a nonexistent bundle path fails.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_NonexistentBundlePath) {
    int const rc = coffin_create("oci-nonexist", "/tmp/coffin_e2e_oci_nonexistent_path_xyz");
    EXPECT_NE(rc, COFFIN_OK);
}

/**
 * @name e2e_OCIBundle_BundleObjectThrowsOnInvalid
 * @brief Verify that the Bundle C++ class throws on invalid bundles.
 */
TEST_F(E2eOCIBundleTest, e2e_OCIBundle_BundleObjectThrowsOnInvalid) {
    EXPECT_THROW(coffin::oci::Bundle("/tmp/coffin_e2e_oci_nonexistent_xyz"), coffin::CoffinException);

    TempDir const dir_no_config("obj_no_config");
    std::filesystem::create_directories(dir_no_config.path() / "rootfs");
    EXPECT_THROW(coffin::oci::Bundle(dir_no_config.path()), coffin::CoffinException);

    TempDir const dir_no_rootfs("obj_no_rootfs");
    std::ofstream(dir_no_rootfs.path() / "config.json") << "{}";
    EXPECT_THROW(coffin::oci::Bundle(dir_no_rootfs.path()), coffin::CoffinException);
}
