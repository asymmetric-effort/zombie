/**
 * @file Container.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Container representation for libcoffin.
 */

#ifndef COFFIN_CONTAINER_CONTAINER_H
#define COFFIN_CONTAINER_CONTAINER_H

#include "coffin/oci/Bundle.h"
#ifdef __linux__
#include "coffin/cgroup/CgroupManager.h"
#include "coffin/ns/NamespaceManager.h"
#include "coffin/security/Capabilities.h"
#include "coffin/security/SeccompFilter.h"
#endif
#include <cstdint>
#include <memory>
#include <string>
#include <sys/types.h>

namespace coffin::container {

/**
 * @name ContainerState
 * @brief Enumerates the possible lifecycle states of a container.
 */
enum class ContainerState : std::uint8_t {
    Created,  ///< Container has been created but not started.
    Running,  ///< Container is running.
    Stopped   ///< Container has been stopped.
};

/**
 * @name stateToString
 * @brief Convert a ContainerState enum to its string representation.
 * @param state The container state to convert.
 * @return String representation of the state.
 */
[[nodiscard]] const char* stateToString(ContainerState state) noexcept;

/**
 * @name Container
 * @brief Represents a container with an ID, state, and OCI bundle.
 *
 * A container is a logical construct that tracks lifecycle state and
 * references an OCI bundle. Actual process spawning is deferred to
 * later stories.
 */
class Container {
public:
    /// @brief The identifier of a process.
    using ProcessId = pid_t;

    /**
     * @name Container
     * @brief Construct a container from an ID and an OCI bundle.
     * @param container_id Unique container identifier.
     * @param bundle The OCI bundle for this container.
     */
    Container(std::string container_id, oci::Bundle bundle);

    /**
     * @name ~Container
     * @brief Default destructor (Rule of Zero).
     */
    ~Container() = default;

    Container(const Container&) = delete;
    Container& operator=(const Container&) = delete;
    Container(Container&&) = default;
    Container& operator=(Container&&) = default;

    /**
     * @name id
     * @brief Return the container identifier.
     * @return Container identifier string.
     */
    [[nodiscard]] const std::string& id() const noexcept;

    /**
     * @name state
     * @brief Return the current container state.
     * @return Current ContainerState.
     */
    [[nodiscard]] ContainerState state() const noexcept;

    /**
     * @name bundle
     * @brief Return a const reference to the OCI bundle.
     * @return Const reference to the OCI bundle.
     */
    [[nodiscard]] const oci::Bundle& bundle() const noexcept;

    /**
     * @name start
     * @brief Transition the container from Created to Running state.
     * @throws coffin::CoffinException if the container is not in Created state.
     */
    void start();

    /**
     * @name stop
     * @brief Transition the container to Stopped state.
     * @throws coffin::CoffinException if the container is not in Running state.
     */
    void stop();

    /**
     * @name kill
     * @brief Send a signal to the container's init process.
     * @param signal Signal number to send (e.g. SIGTERM, SIGKILL).
     * @throws coffin::CoffinException if the container is not in Running state.
     */
    void kill(int signal);

    /**
     * @name pid
     * @brief Return the PID of the container's init process.
     * @return Process ID, or 0 if no process is running.
     */
    [[nodiscard]] ProcessId pid() const noexcept;

private:
    std::string id_;                                 ///< Unique container identifier.
    ContainerState state_{ContainerState::Created};  ///< Current lifecycle state.
    oci::Bundle bundle_;                             ///< OCI bundle for this container.
    ProcessId pid_ = 0;                              ///< PID of the container's init process.
#ifdef __linux__
    std::unique_ptr<ns::NamespaceManager> ns_manager_;       ///< Namespace manager for this container.
    std::unique_ptr<cgroup::CgroupManager> cgroup_manager_;  ///< Cgroup resource limits.
    security::Capabilities capabilities_;                    ///< Capability dropping.
    security::SeccompFilter seccomp_filter_;                 ///< Seccomp BPF filter.
#endif
};

}  // namespace coffin::container

#endif  // COFFIN_CONTAINER_CONTAINER_H
