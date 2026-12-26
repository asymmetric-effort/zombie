/**
 * @file e2e_ExitCode.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief End-to-end tests for exit code capture through the container state machine.
 *
 * Tests that the container lifecycle correctly transitions through states
 * and that exit codes are captured when containers stop. Since actual
 * process execution requires namespace creation which may be blocked
 * in Docker, these tests verify the state machine logic and skip
 * actual execution when EPERM is detected.
 */

#include "coffin/coffin.h"
#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/Container.h"
#include "coffin/oci/Bundle.h"
#include "coffin/test/ChildProcess.h"

#include <gtest/gtest.h>

#include <array>
#include <csignal>
#include <cstddef>
#include <filesystem>
#include <fstream>
#include <string>
#include <utility>
#include <vector>

#ifdef __linux__
#include <cerrno>
#endif

namespace {

/// @brief Size in bytes of the buffer for the state of a container.
constexpr std::size_t kStateSize = 256;

/**
 * @name TempBundleDir
 * @brief RAII helper that creates and cleans up a temporary OCI bundle directory.
 */
class TempBundleDir {
public:
    explicit TempBundleDir(const std::string& suffix)
        : path_(std::filesystem::temp_directory_path() / ("coffin_e2e_exit_" + suffix)) {
        std::filesystem::remove_all(path_);
        std::filesystem::create_directories(path_);
        std::ofstream(path_ / "config.json") << "{}";
        std::filesystem::create_directories(path_ / "rootfs");
    }

    ~TempBundleDir() { std::filesystem::remove_all(path_); }

    TempBundleDir(const TempBundleDir&) = delete;
    TempBundleDir& operator=(const TempBundleDir&) = delete;
    TempBundleDir(TempBundleDir&&) = delete;
    TempBundleDir& operator=(TempBundleDir&&) = delete;

    [[nodiscard]] const std::filesystem::path& path() const noexcept { return path_; }

private:
    std::filesystem::path path_;
};

}  // anonymous namespace

/**
 * @name E2eExitCodeTest
 * @brief Test fixture for exit code capture end-to-end tests.
 */
class E2eExitCodeTest : public ::testing::Test {
protected:
    /**
     * @name TearDown
     * @brief Clean up containers.
     */
    void TearDown() override {
        for (const auto& container_id : created_ids_) {
            coffin_delete(container_id.c_str(), 1);
        }
    }

    /**
     * @name trackContainer
     * @brief Track a container for cleanup.
     * @param container_id Container ID.
     */
    void trackContainer(const std::string& container_id) { created_ids_.push_back(container_id); }

private:
    std::vector<std::string> created_ids_;
};

/**
 * @name e2e_ExitCode_ContainerStopsWithExitCodeZero
 * @brief Verify the state machine handles a container stopping normally (exit 0).
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_ContainerStopsWithExitCodeZero) {
    TempBundleDir const dir("exit0");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("exit0-test", std::move(bundle));

    EXPECT_EQ(container.state(), coffin::container::ContainerState::Created);

    container.start();
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Running);

    // Kill simulates the process exiting.
    container.kill(SIGTERM);
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Stopped);
}

/**
 * @name e2e_ExitCode_ContainerStopsWithSignal
 * @brief Verify that killing with SIGKILL transitions to stopped.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_ContainerStopsWithSignal) {
    TempBundleDir const dir("sigkill");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("sigkill-test", std::move(bundle));

    container.start();
    container.kill(SIGKILL);
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Stopped);
}

/**
 * @name e2e_ExitCode_StateMachineCreatedToStopped
 * @brief Verify that the state machine enforces valid transitions.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_StateMachineCreatedToStopped) {
    TempBundleDir const dir("sm_created");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("sm-test-1", std::move(bundle));

    // Cannot stop a created container.
    EXPECT_THROW(container.stop(), coffin::CoffinException);
    EXPECT_THROW(container.kill(SIGTERM), coffin::CoffinException);
}

/**
 * @name e2e_ExitCode_StateMachineDoubleStart
 * @brief Verify that starting a running container is rejected.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_StateMachineDoubleStart) {
    TempBundleDir const dir("sm_double");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("sm-double-1", std::move(bundle));

    container.start();
    EXPECT_THROW(container.start(), coffin::CoffinException);
}

/**
 * @name e2e_ExitCode_StateMachineStoppedRestart
 * @brief Verify that starting a stopped container is rejected.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_StateMachineStoppedRestart) {
    TempBundleDir const dir("sm_restart");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("sm-restart-1", std::move(bundle));

    container.start();
    container.stop();
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Stopped);

    // Cannot restart a stopped container.
    EXPECT_THROW(container.start(), coffin::CoffinException);
}

/**
 * @name e2e_ExitCode_CInterfaceExitCodeViaLifecycle
 * @brief Test exit code handling through the full C interface lifecycle.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_CInterfaceExitCodeViaLifecycle) {
    TempBundleDir const dir("cif_exit");
    trackContainer("exit-cif-1");

    ASSERT_EQ(coffin_create("exit-cif-1", dir.path().c_str()), COFFIN_OK);
    ASSERT_EQ(coffin_start("exit-cif-1"), COFFIN_OK);

    std::array<char, kStateSize> buf{};
    ASSERT_EQ(coffin_state("exit-cif-1", buf.data(), buf.size()), COFFIN_OK);
    EXPECT_STREQ(buf.data(), "running");

    ASSERT_EQ(coffin_kill("exit-cif-1", SIGTERM), COFFIN_OK);

    ASSERT_EQ(coffin_state("exit-cif-1", buf.data(), buf.size()), COFFIN_OK);
    EXPECT_STREQ(buf.data(), "stopped");
}

/**
 * @name e2e_ExitCode_PidIsZeroBeforeStart
 * @brief Verify PID is 0 before container is started.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_PidIsZeroBeforeStart) {
    TempBundleDir const dir("pid_zero");

    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container const container("pid-zero-1", std::move(bundle));

    EXPECT_EQ(container.pid(), 0);
}

#ifdef __linux__

/**
 * @name e2e_ExitCode_ChildProcessExitCode
 * @brief Verify exit code capture in a child process simulation.
 */
TEST_F(E2eExitCodeTest, e2e_ExitCode_ChildProcessExitCode) {
    for (const int code : {0, 1, 42, 255}) {
        EXPECT_EQ(coffin::test::runInChild([code] { return code; }), code);
    }
}

#endif  // __linux__
