/**
 * @file unit_FileDescriptor.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/ns/FileDescriptor.h"

#include <fcntl.h>
#include <gtest/gtest.h>
#include <unistd.h>

/**
 * @name unit_FileDescriptor_DefaultInvalid
 * @brief Verify that a default-constructed FileDescriptor is invalid.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_DefaultInvalid) {
    coffin::ns::FileDescriptor const fd;
    EXPECT_FALSE(fd.valid());
    EXPECT_EQ(fd.get(), -1);
}

/**
 * @name unit_FileDescriptor_OwnsFd
 * @brief Verify that FileDescriptor owns and reports a valid fd.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_OwnsFd) {
    int const raw = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor const fd(raw);
    EXPECT_TRUE(fd.valid());
    EXPECT_EQ(fd.get(), raw);
}

/**
 * @name unit_FileDescriptor_CloseOnDestruction
 * @brief Verify that the fd is closed when the wrapper is destroyed.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_CloseOnDestruction) {
    int const raw = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw, 0);

    {
        coffin::ns::FileDescriptor const fd(raw);
        EXPECT_TRUE(fd.valid());
    }

    // After destruction, the fd should be closed.
    // Attempting to read from it should fail.
    char buf;
    EXPECT_EQ(::read(raw, &buf, 1), -1);
}

/**
 * @name unit_FileDescriptor_MoveConstructor
 * @brief Verify that move construction transfers ownership.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_MoveConstructor) {
    int const raw = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor fd1(raw);
    coffin::ns::FileDescriptor const fd2(std::move(fd1));

    EXPECT_FALSE(fd1.valid());
    EXPECT_TRUE(fd2.valid());
    EXPECT_EQ(fd2.get(), raw);
}

/**
 * @name unit_FileDescriptor_MoveAssignment
 * @brief Verify that move assignment transfers ownership and closes old fd.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_MoveAssignment) {
    int const raw1 = ::open("/dev/null", O_RDONLY);
    int const raw2 = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw1, 0);
    ASSERT_GE(raw2, 0);

    coffin::ns::FileDescriptor fd1(raw1);
    coffin::ns::FileDescriptor fd2(raw2);

    fd2 = std::move(fd1);

    EXPECT_FALSE(fd1.valid());
    EXPECT_TRUE(fd2.valid());
    EXPECT_EQ(fd2.get(), raw1);

    // raw2 should have been closed by the assignment.
    char buf;
    EXPECT_EQ(::read(raw2, &buf, 1), -1);
}

/**
 * @name unit_FileDescriptor_Release
 * @brief Verify that release gives up ownership without closing.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_Release) {
    int const raw = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor fd(raw);
    int const released = fd.release();

    EXPECT_EQ(released, raw);
    EXPECT_FALSE(fd.valid());

    // The fd should still be open since we released it.
    char buf;
    EXPECT_GE(::read(released, &buf, 1), 0);
    ::close(released);
}

/**
 * @name unit_FileDescriptor_ExplicitClose
 * @brief Verify that explicit close invalidates the wrapper.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_ExplicitClose) {
    int const raw = ::open("/dev/null", O_RDONLY);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor fd(raw);
    fd.close();

    EXPECT_FALSE(fd.valid());
    EXPECT_EQ(fd.get(), -1);
}

#endif  // __linux__
