/**
 * @file unit_FileDescriptor.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 */

#include <utility>
#ifdef __linux__

#include "coffin/ns/FileDescriptor.h"

#include <gtest/gtest.h>

#include <fcntl.h>
#include <memory>
#include <unistd.h>

namespace {

/**
 * @name isOpen
 * @brief Check whether a file descriptor is open.
 * @param descriptor The file descriptor.
 * @return True if it is open.
 */
bool isOpen(int descriptor) { return ::fcntl(descriptor, F_GETFD) != -1; }

}  // namespace

/**
 * @name unit_FileDescriptor_DefaultInvalid
 * @brief Verify that a default-constructed FileDescriptor is invalid.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_DefaultInvalid) {
    coffin::ns::FileDescriptor const descriptor;
    EXPECT_FALSE(descriptor.valid());
    EXPECT_EQ(descriptor.get(), -1);
}

/**
 * @name unit_FileDescriptor_OwnsFd
 * @brief Verify that FileDescriptor owns and reports a valid descriptor.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_OwnsFd) {
    int const raw = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor const descriptor(raw);
    EXPECT_TRUE(descriptor.valid());
    EXPECT_EQ(descriptor.get(), raw);
}

/**
 * @name unit_FileDescriptor_CloseOnDestruction
 * @brief Verify that the fd is closed when the wrapper is destroyed.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_CloseOnDestruction) {
    int const raw = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(raw, 0);

    {
        coffin::ns::FileDescriptor const descriptor(raw);
        EXPECT_TRUE(descriptor.valid());
    }

    // After destruction, the fd should be closed.
    EXPECT_FALSE(isOpen(raw));
}

/**
 * @name unit_FileDescriptor_MoveConstructor
 * @brief Verify that move construction transfers ownership.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_MoveConstructor) {
    int const raw = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(raw, 0);

    auto source = std::make_unique<coffin::ns::FileDescriptor>(raw);
    coffin::ns::FileDescriptor const target(std::move(*source));

    // The source owns nothing after the move, so it must not close the descriptor.
    source.reset();
    EXPECT_EQ(target.get(), raw);
    EXPECT_TRUE(isOpen(raw));
}

/**
 * @name unit_FileDescriptor_MoveAssignment
 * @brief Verify that move assignment transfers ownership and closes old descriptor.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_MoveAssignment) {
    int const moved = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    int const replaced = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(moved, 0);
    ASSERT_GE(replaced, 0);

    auto source = std::make_unique<coffin::ns::FileDescriptor>(moved);
    coffin::ns::FileDescriptor target(replaced);
    target = std::move(*source);

    // The source owns nothing after the move, so it must not close the descriptor.
    source.reset();
    EXPECT_EQ(target.get(), moved);
    EXPECT_TRUE(isOpen(moved));
    EXPECT_FALSE(isOpen(replaced));
}

/**
 * @name unit_FileDescriptor_Release
 * @brief Verify that release gives up ownership without closing.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_Release) {
    int const raw = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor descriptor(raw);
    int const released = descriptor.release();

    EXPECT_EQ(released, raw);
    EXPECT_FALSE(descriptor.valid());

    // The fd should still be open since we released it.
    EXPECT_TRUE(isOpen(released));
    ::close(released);
}

/**
 * @name unit_FileDescriptor_ExplicitClose
 * @brief Verify that explicit close invalidates the wrapper.
 */
TEST(FileDescriptorTest, unit_FileDescriptor_ExplicitClose) {
    int const raw = ::open("/dev/null", O_RDONLY | O_CLOEXEC);
    ASSERT_GE(raw, 0);

    coffin::ns::FileDescriptor descriptor(raw);
    descriptor.close();

    EXPECT_FALSE(descriptor.valid());
    EXPECT_EQ(descriptor.get(), -1);
    EXPECT_FALSE(isOpen(raw));
}

#endif  // __linux__
