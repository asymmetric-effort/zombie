/**
 * @file unit_Container.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/container/Container.h"
#include "coffin/oci/Bundle.h"
#include "coffin/test/TempBundle.h"

#include <gtest/gtest.h>

#include <csignal>
#include <filesystem>
#include <string>
#include <utility>

/**
 * @name unit_Container_InitialState
 * @brief Verify that a newly created container is in Created state.
 */
TEST(ContainerTest, unit_Container_InitialState) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container const container("test-1", std::move(bundle));

    EXPECT_EQ(container.id(), "test-1");
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Created);
}

/**
 * @name unit_Container_StartTransition
 * @brief Verify that start transitions from Created to Running.
 */
TEST(ContainerTest, unit_Container_StartTransition) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-2", std::move(bundle));

    container.start();
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Running);
}

/**
 * @name unit_Container_StopTransition
 * @brief Verify that stop transitions from Running to Stopped.
 */
TEST(ContainerTest, unit_Container_StopTransition) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-3", std::move(bundle));

    container.start();
    container.stop();
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Stopped);
}

/**
 * @name unit_Container_DoubleStart
 * @brief Verify that starting a running container throws.
 */
TEST(ContainerTest, unit_Container_DoubleStart) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-4", std::move(bundle));

    container.start();
    EXPECT_THROW(container.start(), coffin::CoffinException);
}

/**
 * @name unit_Container_StopWithoutStart
 * @brief Verify that stopping a created container throws.
 */
TEST(ContainerTest, unit_Container_StopWithoutStart) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-5", std::move(bundle));

    EXPECT_THROW(container.stop(), coffin::CoffinException);
}

/**
 * @name unit_Container_KillRunning
 * @brief Verify that kill transitions a running container to stopped.
 */
TEST(ContainerTest, unit_Container_KillRunning) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-6", std::move(bundle));

    container.start();
    container.kill(SIGKILL);
    EXPECT_EQ(container.state(), coffin::container::ContainerState::Stopped);
}

/**
 * @name unit_Container_KillNotRunning
 * @brief Verify that kill on a non-running container throws.
 */
TEST(ContainerTest, unit_Container_KillNotRunning) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    coffin::container::Container container("test-7", std::move(bundle));

    EXPECT_THROW(container.kill(SIGKILL), coffin::CoffinException);
}

/**
 * @name unit_Container_StateToString
 * @brief Verify the stateToString conversion function.
 */
TEST(ContainerTest, unit_Container_StateToString) {
    EXPECT_STREQ(coffin::container::stateToString(coffin::container::ContainerState::Created), "created");
    EXPECT_STREQ(coffin::container::stateToString(coffin::container::ContainerState::Running), "running");
    EXPECT_STREQ(coffin::container::stateToString(coffin::container::ContainerState::Stopped), "stopped");
}

/**
 * @name unit_Container_BundleAccess
 * @brief Verify that the container exposes its bundle.
 */
TEST(ContainerTest, unit_Container_BundleAccess) {
    coffin::test::TempBundle const dir;
    coffin::oci::Bundle bundle(dir.path());
    auto expected_path = bundle.path();
    coffin::container::Container const container("test-8", std::move(bundle));

    EXPECT_EQ(container.bundle().path(), expected_path);
}
