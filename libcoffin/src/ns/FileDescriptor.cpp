/**
 * @file FileDescriptor.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief RAII wrapper for Linux file descriptors.
 */

#ifdef __linux__

#include "coffin/ns/FileDescriptor.h"

#include <unistd.h>

namespace coffin::ns {

/**
 * @name FileDescriptor
 * @brief Construct an empty wrapper.
 */
FileDescriptor::FileDescriptor() = default;

/**
 * @name FileDescriptor
 * @brief Construct from a raw file descriptor.
 * @param descriptor The raw file descriptor to own.
 */
FileDescriptor::FileDescriptor(int descriptor) noexcept : fd_(descriptor) {}

/**
 * @name ~FileDescriptor
 * @brief Close the owned file descriptor if valid.
 */
FileDescriptor::~FileDescriptor() { close(); }

/**
 * @name FileDescriptor
 * @brief Move constructor. Transfers ownership of the file descriptor.
 * @param other The source FileDescriptor to move from.
 */
FileDescriptor::FileDescriptor(FileDescriptor&& other) noexcept : fd_(other.fd_) { other.fd_ = -1; }

/**
 * @name operator=
 * @brief Move assignment. Closes any currently owned descriptor and takes ownership.
 * @param other The source FileDescriptor to move from.
 * @return Reference to this.
 */
FileDescriptor& FileDescriptor::operator=(FileDescriptor&& other) noexcept {
    if (this != &other) {
        close();
        fd_ = other.fd_;
        other.fd_ = -1;
    }
    return *this;
}

/**
 * @name get
 * @brief Return the raw file descriptor value.
 * @return The raw file descriptor, or -1 if empty.
 */
int FileDescriptor::get() const noexcept { return fd_; }

/**
 * @name valid
 * @brief Check whether this wrapper holds a valid file descriptor.
 * @return True if the file descriptor is >= 0.
 */
bool FileDescriptor::valid() const noexcept { return fd_ >= 0; }

/**
 * @name release
 * @brief Release ownership of the file descriptor without closing it.
 * @return The raw file descriptor.
 */
int FileDescriptor::release() noexcept {
    int const descriptor = fd_;
    fd_ = -1;
    return descriptor;
}

/**
 * @name close
 * @brief Close the file descriptor and reset to -1.
 */
void FileDescriptor::close() noexcept {
    if (fd_ >= 0) {
        ::close(fd_);
        fd_ = -1;
    }
}

}  // namespace coffin::ns

#endif  // __linux__
