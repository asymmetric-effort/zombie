/**
 * @file Observer.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Observability interface for sending log and stats messages
 *        over Unix domain sockets in a protobuf-compatible binary format.
 */

#ifndef COFFIN_OBSERVABILITY_OBSERVER_H
#define COFFIN_OBSERVABILITY_OBSERVER_H

#include <cstdint>
#include <mutex>
#include <string>
#include <vector>

namespace coffin::observability {

/**
 * @name Severity
 * @brief Log severity levels matching the proto/log/log.proto Severity enum.
 */
enum class Severity : std::uint8_t {
    Unspecified = 0,
    Emergency = 1,
    Alert = 2,
    Critical = 3,
    Error = 4,
    Warning = 5,
    Notice = 6,
    Informational = 7,
    Debug = 8
};

/**
 * @name LogEntry
 * @brief A single log entry matching proto/log/log.proto LogRecord.
 */
struct LogEntry {
    /// @name timestamp_unix_nano
    /// @brief Timestamp in nanoseconds since epoch.
    std::int64_t timestamp_unix_nano = 0;
    /// @name severity
    /// @brief Severity level.
    Severity severity = Severity::Informational;
    /// @name message
    /// @brief Log message bytes.
    std::vector<std::uint8_t> message;
    /// @name container_id
    /// @brief Container identifier.
    std::string container_id;
    /// @name operation
    /// @brief Operation name (e.g. "create", "start").
    std::string operation;
};

/**
 * @name StatsEntry
 * @brief A single stats entry matching proto/stats/stats.proto StatsEntry.
 */
struct StatsEntry {
    /// @name key
    /// @brief Metric key bytes.
    std::vector<std::uint8_t> key;
    /// @name value
    /// @brief Metric value (uint64 for simplicity).
    std::uint64_t value = 0;
};

/**
 * @name StatsMessage
 * @brief Container stats message matching proto/stats/stats.proto StatsMessage.
 */
struct StatsMessage {
    /// @name container_id
    /// @brief Container identifier.
    std::string container_id;
    /// @name healthy
    /// @brief Health flag.
    bool healthy = true;
    /// @name heartbeat
    /// @brief Heartbeat counter.
    std::uint64_t heartbeat = 0;
    /// @name memory_bytes
    /// @brief Memory usage in bytes.
    std::uint64_t memory_bytes = 0;
    /// @name cpu_usage_usec
    /// @brief CPU usage in microseconds.
    std::uint64_t cpu_usage_usec = 0;
    /// @name pid_count
    /// @brief Number of processes.
    std::uint64_t pid_count = 0;
    /// @name extra_entries
    /// @brief Additional stats entries.
    std::vector<StatsEntry> extra_entries;
};

/**
 * @name Observer
 * @brief Sends protobuf-compatible log entries and stats messages over
 *        Unix domain sockets to zombie-logs and zombie-stats.
 *
 * Socket paths are configurable. If a socket is unavailable, the Observer
 * silently disables sending (no errors propagated to container operations).
 * RAII socket management with automatic reconnection on send failure.
 *
 * The binary format is a manual protobuf-compatible serialization (wire
 * format) so that the Go side can deserialize using standard protobuf
 * libraries.
 */
class Observer {
public:
    /**
     * @name Observer
     * @brief Default constructor with no sockets configured.
     */
    Observer();

    /**
     * @name ~Observer
     * @brief Destructor. Closes any open sockets.
     */
    ~Observer();

    /// @name Observer
    /// @brief Not copyable, because it owns its sockets.
    Observer(const Observer&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it owns its sockets.
    Observer& operator=(const Observer&) = delete;

    /// @name Observer
    /// @brief Not movable, because its lock cannot move.
    Observer(Observer&&) = delete;

    /// @name operator=
    /// @brief Not movable, because its lock cannot move.
    Observer& operator=(Observer&&) = delete;

    /**
     * @name setLogSocket
     * @brief Set the Unix domain socket path for log delivery.
     * @param path Path to the Unix domain socket.
     */
    void setLogSocket(const std::string& path);

    /**
     * @name setStatsSocket
     * @brief Set the Unix domain socket path for stats delivery.
     * @param path Path to the Unix domain socket.
     */
    void setStatsSocket(const std::string& path);

    /**
     * @name sendLog
     * @brief Send a log entry to the log socket.
     * @param entry The log entry to send.
     *
     * Silently does nothing if the socket is not configured or unreachable.
     */
    void sendLog(const LogEntry& entry);

    /**
     * @name sendStats
     * @brief Send a stats message to the stats socket.
     * @param msg The stats message to send.
     *
     * Silently does nothing if the socket is not configured or unreachable.
     */
    void sendStats(const StatsMessage& msg);

    /**
     * @name logSocketPath
     * @brief Return the configured log socket path.
     * @return Log socket path, or empty string if not configured.
     */
    [[nodiscard]] const std::string& logSocketPath() const noexcept;

    /**
     * @name statsSocketPath
     * @brief Return the configured stats socket path.
     * @return Stats socket path, or empty string if not configured.
     */
    [[nodiscard]] const std::string& statsSocketPath() const noexcept;

    /**
     * @name isLogConnected
     * @brief Check whether the log socket is currently connected.
     * @return True if connected.
     */
    [[nodiscard]] bool isLogConnected() const noexcept;

    /**
     * @name isStatsConnected
     * @brief Check whether the stats socket is currently connected.
     * @return True if connected.
     */
    [[nodiscard]] bool isStatsConnected() const noexcept;

    /**
     * @name serializeLogEntry
     * @brief Serialize a LogEntry to protobuf-compatible wire format.
     * @param entry The log entry to serialize.
     * @return Serialized bytes.
     */
    [[nodiscard]] static std::vector<std::uint8_t> serializeLogEntry(const LogEntry& entry);

    /**
     * @name serializeStatsMessage
     * @brief Serialize a StatsMessage to protobuf-compatible wire format.
     * @param msg The stats message to serialize.
     * @return Serialized bytes.
     */
    [[nodiscard]] static std::vector<std::uint8_t> serializeStatsMessage(const StatsMessage& msg);

private:
    /**
     * @name connectSocket
     * @brief Attempt to connect to a Unix domain socket.
     * @param path Socket path.
     * @return File descriptor on success, -1 on failure.
     */
    static int connectSocket(const std::string& path);

    /**
     * @name closeSocket
     * @brief Close a socket file descriptor.
     * @param descriptor Socket file descriptor to close.
     */
    static void closeSocket(int& descriptor);

    /**
     * @name sendData
     * @brief Send raw data to a socket, reconnecting on failure.
     * @param descriptor Reference to the socket descriptor (may be updated on reconnect).
     * @param path Socket path for reconnection.
     * @param data Data bytes to send.
     * @return True if data was sent successfully.
     */
    static bool sendData(int& descriptor, const std::string& path, const std::vector<std::uint8_t>& data);

    /// @name mutex_
    /// @brief Protects socket state.
    std::mutex mutex_;
    /// @name log_path_
    /// @brief Log socket path.
    std::string log_path_;
    /// @name stats_path_
    /// @brief Stats socket path.
    std::string stats_path_;
    /// @name log_fd_
    /// @brief Log socket file descriptor.
    int log_fd_ = -1;
    /// @name stats_fd_
    /// @brief Stats socket file descriptor.
    int stats_fd_ = -1;
};

}  // namespace coffin::observability

#endif  // COFFIN_OBSERVABILITY_OBSERVER_H
