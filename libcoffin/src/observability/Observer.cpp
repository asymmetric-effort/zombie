/**
 * @file Observer.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Observability interface implementation for log and stats delivery
 *        over Unix domain sockets with protobuf-compatible wire format.
 */

#include "coffin/observability/Observer.h"

#include <algorithm>
#include <array>
#include <cstddef>
#include <cstdint>
#include <iterator>
#include <mutex>
#include <string>
#include <string_view>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>
#include <utility>
#include <vector>

namespace coffin::observability {

namespace {

/// @name Bytes
/// @brief Bytes of a serialized message.
using Bytes = std::vector<std::uint8_t>;

/// @brief Number of value bits in each byte of a varint.
constexpr unsigned int kVarintBits = 7;

/// @brief Mask of the value bits in a byte of a varint.
constexpr std::uint64_t kVarintMask = 0x7F;

/// @brief Bit that shows that a varint has more bytes.
constexpr std::uint64_t kVarintMore = 0x80;

/// @brief Number of bits of the wire type in a field tag.
constexpr unsigned int kWireTypeBits = 3;

/// @brief Mask of one byte.
constexpr std::uint32_t kByteMask = 0xFF;

/// @brief Positions in bits of the bytes of a length prefix, highest first.
constexpr std::array<unsigned int, 4> kLengthShifts = {24, 16, 8, 0};

/// @brief Usual size in bytes of a log entry without its message.
constexpr std::size_t kLogEntrySize = 64;

/// @brief Usual size in bytes of a stats message.
constexpr std::size_t kStatsMessageSize = 128;

/**
 * @name WireType
 * @brief How protobuf encodes the value of a field.
 */
enum class WireType : std::uint8_t {
    Varint = 0,           ///< A varint.
    LengthDelimited = 2,  ///< A length and that number of bytes.
};

/**
 * @name Field
 * @brief A field of a protobuf message.
 */
struct Field {
    /// @name number
    /// @brief Protobuf field number.
    std::uint32_t number;
};

/**
 * @name encodeVarint
 * @brief Encode a uint64_t as a protobuf varint.
 * @param value The value to encode.
 * @param out Output vector to append bytes to.
 */
void encodeVarint(std::uint64_t value, Bytes& out) {
    while (value > kVarintMask) {
        out.push_back(static_cast<std::uint8_t>((value & kVarintMask) | kVarintMore));
        value >>= kVarintBits;
    }
    out.push_back(static_cast<std::uint8_t>(value));
}

/**
 * @name encodeTag
 * @brief Encode a protobuf field tag (field number + wire type).
 * @param field The field.
 * @param type The wire type of the field.
 * @param out Output vector to append bytes to.
 */
void encodeTag(Field field, WireType type, Bytes& out) {
    encodeVarint((std::uint64_t{field.number} << kWireTypeBits) | static_cast<std::uint64_t>(type), out);
}

/**
 * @name encodeVarintField
 * @brief Encode a varint field (tag + varint value).
 * @param field The field.
 * @param value The varint value.
 * @param out Output vector.
 */
void encodeVarintField(Field field, std::uint64_t value, Bytes& out) {
    if (value == 0) {
        return;  // Proto3 default: skip zero values.
    }
    encodeTag(field, WireType::Varint, out);
    encodeVarint(value, out);
}

/**
 * @name encodeBytesField
 * @brief Encode a length-delimited field: bytes, a string or a submessage.
 * @param field The field.
 * @param data A range of bytes or characters.
 * @param out Output vector.
 */
template <typename Range>
void encodeBytesField(Field field, const Range& data, Bytes& out) {
    if (data.empty()) {
        return;  // Proto3 default: skip empty values.
    }
    encodeTag(field, WireType::LengthDelimited, out);
    encodeVarint(data.size(), out);
    out.insert(out.end(), data.begin(), data.end());
}

/**
 * @name frame
 * @brief Put the length of a message before it, as 4 bytes in big-endian order.
 * @param data The serialized message.
 * @return The bytes to send.
 */
Bytes frame(const Bytes& data) {
    Bytes framed;
    framed.reserve(kLengthShifts.size() + data.size());
    const auto length = static_cast<std::uint32_t>(data.size());
    std::ranges::transform(kLengthShifts, std::back_inserter(framed), [length](unsigned int shift) noexcept {
        return static_cast<std::uint8_t>((length >> shift) & kByteMask);
    });
    framed.insert(framed.end(), data.begin(), data.end());
    return framed;
}

/**
 * @name toSocketAddress
 * @brief Convert an address to the type that the socket functions take.
 * @param address The address of any socket family.
 * @return The same address.
 */
const sockaddr* toSocketAddress(const void* address) { return static_cast<const sockaddr*>(address); }

}  // namespace

/**
 * @name Observer
 * @brief Default constructor with no sockets configured.
 */
Observer::Observer() = default;

/**
 * @name ~Observer
 * @brief Destructor. Closes any open sockets.
 */
Observer::~Observer() {
    closeSocket(log_fd_);
    closeSocket(stats_fd_);
}

/**
 * @name setLogSocket
 * @brief Set the Unix domain socket path for log delivery.
 * @param path Path to the Unix domain socket.
 */
void Observer::setLogSocket(const std::string& path) {
    std::scoped_lock const lock(mutex_);
    if (log_fd_ >= 0) {
        closeSocket(log_fd_);
    }
    log_path_ = path;
    log_fd_ = connectSocket(log_path_);
}

/**
 * @name setStatsSocket
 * @brief Set the Unix domain socket path for stats delivery.
 * @param path Path to the Unix domain socket.
 */
void Observer::setStatsSocket(const std::string& path) {
    std::scoped_lock const lock(mutex_);
    if (stats_fd_ >= 0) {
        closeSocket(stats_fd_);
    }
    stats_path_ = path;
    stats_fd_ = connectSocket(stats_path_);
}

/**
 * @name sendLog
 * @brief Send a log entry to the log socket.
 * @param entry The log entry to send.
 */
void Observer::sendLog(const LogEntry& entry) {
    std::scoped_lock const lock(mutex_);
    if (log_path_.empty()) {
        return;  // No socket configured; silently do nothing.
    }
    sendData(log_fd_, log_path_, frame(serializeLogEntry(entry)));
}

/**
 * @name sendStats
 * @brief Send a stats message to the stats socket.
 * @param msg The stats message to send.
 */
void Observer::sendStats(const StatsMessage& msg) {
    std::scoped_lock const lock(mutex_);
    if (stats_path_.empty()) {
        return;  // No socket configured; silently do nothing.
    }
    sendData(stats_fd_, stats_path_, frame(serializeStatsMessage(msg)));
}

/**
 * @name logSocketPath
 * @brief Return the configured log socket path.
 * @return Log socket path, or empty string if not configured.
 */
const std::string& Observer::logSocketPath() const noexcept { return log_path_; }

/**
 * @name statsSocketPath
 * @brief Return the configured stats socket path.
 * @return Stats socket path, or empty string if not configured.
 */
const std::string& Observer::statsSocketPath() const noexcept { return stats_path_; }

/**
 * @name isLogConnected
 * @brief Check whether the log socket is currently connected.
 * @return True if connected.
 */
bool Observer::isLogConnected() const noexcept { return log_fd_ >= 0; }

/**
 * @name isStatsConnected
 * @brief Check whether the stats socket is currently connected.
 * @return True if connected.
 */
bool Observer::isStatsConnected() const noexcept { return stats_fd_ >= 0; }

/**
 * @name serializeLogEntry
 * @brief Serialize a LogEntry to protobuf-compatible wire format.
 *
 * Serializes as a LogRecord message:
 *   field 1 (int64): timestamp_unix_nano
 *   field 2 (enum/int32): severity
 *   field 3 (bytes): message
 *   field 4 (map<string, bytes>): structured_data with container_id and operation
 *
 * @param entry The log entry to serialize.
 * @return Serialized bytes.
 */
std::vector<std::uint8_t> Observer::serializeLogEntry(const LogEntry& entry) {
    std::vector<std::uint8_t> out;
    out.reserve(kLogEntrySize + entry.message.size());

    // Field 1: timestamp_unix_nano (int64, varint).
    encodeVarintField({1}, static_cast<std::uint64_t>(entry.timestamp_unix_nano), out);

    // Field 2: severity (enum, varint).
    encodeVarintField({2}, static_cast<std::uint64_t>(entry.severity), out);

    // Field 3: message (bytes).
    encodeBytesField({3}, entry.message, out);

    // Field 4: structured_data (map<string, bytes>).
    // Proto3 maps serialize as repeated submessages with key=1, value=2.
    if (!entry.container_id.empty()) {
        std::vector<std::uint8_t> map_entry;
        encodeBytesField({1}, std::string_view("container_id"), map_entry);
        encodeBytesField({2}, entry.container_id, map_entry);
        encodeBytesField({4}, map_entry, out);
    }
    if (!entry.operation.empty()) {
        std::vector<std::uint8_t> map_entry;
        encodeBytesField({1}, std::string_view("operation"), map_entry);
        encodeBytesField({2}, entry.operation, map_entry);
        encodeBytesField({4}, map_entry, out);
    }

    return out;
}

/**
 * @name serializeStatsMessage
 * @brief Serialize a StatsMessage to protobuf-compatible wire format.
 *
 * Serializes as a StatsMessage:
 *   field 1 (bool): healthy
 *   field 2 (uint64): heartbeat
 *   field 3 (repeated StatsEntry): entries
 *
 * StatsEntry submessage:
 *   field 1 (bytes): key
 *   field 2 (StatsValue): value as uint64_value (field 4 in oneof)
 *
 * @param msg The stats message to serialize.
 * @return Serialized bytes.
 */
std::vector<std::uint8_t> Observer::serializeStatsMessage(const StatsMessage& msg) {
    std::vector<std::uint8_t> out;
    out.reserve(kStatsMessageSize);

    // Field 1: healthy (bool).
    encodeVarintField({1}, msg.healthy ? 1 : 0, out);

    // Field 2: heartbeat (uint64).
    encodeVarintField({2}, msg.heartbeat, out);

    // Built-in stats entries: memory, cpu, pid_count.
    // Each is a StatsEntry submessage (field 3).

    auto encodeStatsEntryUint64 = [&out](const std::string& key_str, std::uint64_t value) {
        if (value == 0) {
            return;
        }
        std::vector<std::uint8_t> entry;
        // StatsEntry.key (field 1, bytes).
        encodeBytesField({1}, key_str, entry);
        // StatsEntry.value (field 2, submessage StatsValue).
        // StatsValue.uint64_value is field 4 (varint).
        std::vector<std::uint8_t> stats_value;
        encodeVarintField({4}, value, stats_value);
        encodeBytesField({2}, stats_value, entry);
        encodeBytesField({3}, entry, out);
    };

    encodeStatsEntryUint64("memory_bytes", msg.memory_bytes);
    encodeStatsEntryUint64("cpu_usage_usec", msg.cpu_usage_usec);
    encodeStatsEntryUint64("pid_count", msg.pid_count);

    // Extra entries.
    for (const auto& extra : msg.extra_entries) {
        std::vector<std::uint8_t> entry;
        encodeBytesField({1}, extra.key, entry);
        std::vector<std::uint8_t> stats_value;
        encodeVarintField({4}, extra.value, stats_value);
        encodeBytesField({2}, stats_value, entry);
        encodeBytesField({3}, entry, out);
    }

    return out;
}

/**
 * @name connectSocket
 * @brief Attempt to connect to a Unix domain socket.
 * @param path Socket path.
 * @return File descriptor on success, -1 on failure.
 */
int Observer::connectSocket(const std::string& path) {
    if (path.empty()) {
        return -1;
    }

    int const descriptor = ::socket(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0);
    if (descriptor < 0) {
        return -1;
    }

    sockaddr_un addr{};
    addr.sun_family = AF_UNIX;
    if (path.size() >= sizeof(addr.sun_path)) {
        ::close(descriptor);
        return -1;
    }
    std::ranges::copy(path, std::begin(addr.sun_path));

    if (::connect(descriptor, toSocketAddress(&addr), sizeof(addr)) != 0) {
        ::close(descriptor);
        return -1;
    }

    return descriptor;
}

/**
 * @name closeSocket
 * @brief Close a socket file descriptor.
 * @param descriptor Socket file descriptor to close.
 */
void Observer::closeSocket(int& descriptor) {
    if (descriptor >= 0) {
        ::close(descriptor);
        descriptor = -1;
    }
}

/**
 * @name sendData
 * @brief Send raw data to a socket, reconnecting on failure.
 * @param descriptor Reference to the socket descriptor (may be updated on reconnect).
 * @param path Socket path for reconnection.
 * @param data Data bytes to send.
 * @return True if data was sent successfully.
 */
bool Observer::sendData(int& descriptor, const std::string& path, const std::vector<std::uint8_t>& data) {
    if (data.empty()) {
        return true;
    }

    // Try to send.
    if (descriptor >= 0) {
        auto const sent = ::send(descriptor, data.data(), data.size(), MSG_NOSIGNAL);
        if (std::cmp_equal(sent, data.size())) {
            return true;
        }
        // Send failed; close and try reconnect.
        closeSocket(descriptor);
    }

    // Reconnect attempt.
    descriptor = connectSocket(path);
    if (descriptor < 0) {
        return false;  // Silently fail.
    }

    auto const sent = ::send(descriptor, data.data(), data.size(), MSG_NOSIGNAL);
    if (std::cmp_not_equal(sent, data.size())) {
        closeSocket(descriptor);
        return false;
    }

    return true;
}

}  // namespace coffin::observability
