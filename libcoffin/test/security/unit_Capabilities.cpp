/**
 * @file unit_Capabilities.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#ifdef __linux__

#include "coffin/security/Capabilities.h"

#include <gtest/gtest.h>

/**
 * @name unit_Capabilities_Construction
 * @brief Verify that Capabilities default-constructs.
 */
TEST(CapabilitiesTest, unit_Capabilities_Construction) {
    coffin::security::Capabilities const caps;
    // Should construct without issues.
    (void)caps;
}

/**
 * @name unit_Capabilities_LastCapability
 * @brief Verify that lastCapability returns a reasonable value.
 */
TEST(CapabilitiesTest, unit_Capabilities_LastCapability) {
    int const last = coffin::security::Capabilities::lastCapability();

    // On modern kernels, the last capability should be >= 0.
    // On systems without /proc, it may return -1.
    if (last >= 0) {
        // CAP_CHOWN (0) through at least CAP_CHECKPOINT_RESTORE (40).
        EXPECT_GE(last, 20);
        EXPECT_LE(last, 100);
    }
}

/**
 * @name unit_Capabilities_SetNoNewPrivs
 * @brief Verify that setNoNewPrivs succeeds.
 *
 * Note: This is a one-way operation. Once set, it cannot be unset.
 * This is acceptable in test processes.
 */
TEST(CapabilitiesTest, unit_Capabilities_SetNoNewPrivs) {
    coffin::security::Capabilities caps;

    bool const result = caps.setNoNewPrivs();
    EXPECT_TRUE(result);
}

/**
 * @name unit_Capabilities_IsNoNewPrivsSet
 * @brief Verify that isNoNewPrivsSet returns true after setting.
 */
TEST(CapabilitiesTest, unit_Capabilities_IsNoNewPrivsSet) {
    coffin::security::Capabilities caps;

    // Set no_new_privs (may already be set from previous test).
    caps.setNoNewPrivs();

    EXPECT_TRUE(coffin::security::Capabilities::isNoNewPrivsSet());
}

/**
 * @name unit_Capabilities_DropAll
 * @brief Verify that dropAll completes without crashing.
 *
 * In restricted environments (Docker), some drops may fail with EPERM
 * but the overall operation should return true (tolerating EPERM).
 */
TEST(CapabilitiesTest, unit_Capabilities_DropAll) {
    coffin::security::Capabilities caps;

    bool const result = caps.dropAll();
    // Should succeed or tolerate permission errors.
    EXPECT_TRUE(result);
}

/**
 * @name unit_Capabilities_CopyConstructor
 * @brief Verify that Capabilities can be copy-constructed.
 */
TEST(CapabilitiesTest, unit_Capabilities_CopyConstructor) {
    coffin::security::Capabilities const caps1;
    coffin::security::Capabilities const caps2(caps1);
    (void)caps2;
}

#endif  // __linux__
