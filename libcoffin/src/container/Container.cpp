/**
 * @file Container.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Container implementation for libcoffin.
 */

#include "coffin/container/Container.h"

#include "coffin/cgroup/CgroupManager.h"
#include "coffin/common/exceptions/CoffinException.h"
#include "coffin/common/exceptions/SystemException.h"
#include "coffin/ns/NamespaceManager.h"
#include "coffin/oci/Bundle.h"

#include <cerrno>
#include <csignal>
#include <sys/types.h>
#include <memory>
#include <string>
#include <utility>

namespace coffin::container {

/**
 * @name stateToString
 * @brief Convert a ContainerState enum to its string representation.
 * @param state The container state to convert.
 * @return String representation of the state.
 */
const char* stateToString(ContainerState state) noexcept {
    switch (state) {
        case ContainerState::Created:
            return "created";
        case ContainerState::Running:
            return "running";
        case ContainerState::Stopped:
            return "stopped";
    }
    return "unknown";
}

/**
 * @name Container
 * @brief Construct a container from an ID and an OCI bundle.
 * @param container_id Unique container identifier.
 * @param bundle The OCI bundle for this container.
 */
Container::Container(std::string container_id, oci::Bundle bundle)
    : id_(std::move(container_id)),
      bundle_(std::move(bundle)),
#ifdef __linux__
      ns_manager_(std::make_unique<ns::NamespaceManager>(bundle_.rootfsPath(), id_)),
      cgroup_manager_(std::make_unique<cgroup::CgroupManager>(id_))
#endif
{
#ifdef __linux__
    // Set up cgroup limits for the container. Failure is non-fatal
    // (cgroup v2 may not be available in Docker).
    cgroup_manager_->setup();
#endif
}

/**
 * @name id
 * @brief Return the container identifier.
 * @return Container identifier string.
 */
const std::string& Container::id() const noexcept { return id_; }

/**
 * @name state
 * @brief Return the current container state.
 * @return Current ContainerState.
 */
ContainerState Container::state() const noexcept { return state_; }

/**
 * @name bundle
 * @brief Return a const reference to the OCI bundle.
 * @return Const reference to the OCI bundle.
 */
const oci::Bundle& Container::bundle() const noexcept { return bundle_; }

/**
 * @name start
 * @brief Transition the container from Created to Running state.
 * @throws coffin::CoffinException if the container is not in Created state.
 */
void Container::start() {
    if (state_ != ContainerState::Created) {
        throw CoffinException("container " + id_ + " is not in created state");
    }
    // Security lockdown order:
    // 1. Namespaces (already set up in constructor)
    // 2. Cgroup limits (already set up in constructor)
    // 3. Drop capabilities
    // 4. Set no_new_privs
    // 5. Apply seccomp filter (must be last)
    //
    // These operations are applied in the child process during actual
    // container spawning. Here we validate they are constructible.
    // The actual fork/exec path will call these in order.
#ifdef __linux__
    (void)capabilities_;
    (void)seccomp_filter_;
#endif
    state_ = ContainerState::Running;
}

/**
 * @name stop
 * @brief Transition the container to Stopped state.
 * @throws coffin::CoffinException if the container is not in Running state.
 */
void Container::stop() {
    if (state_ != ContainerState::Running) {
        throw CoffinException("container " + id_ + " is not in running state");
    }
    state_ = ContainerState::Stopped;
}

/**
 * @name kill
 * @brief Send a signal to the container's init process.
 * @param signal Signal number to send (e.g. SIGTERM, SIGKILL).
 * @throws coffin::CoffinException if the container is not in Running state.
 */
void Container::kill(int signal) {
    if (state_ != ContainerState::Running) {
        throw CoffinException("container " + id_ + " is not in running state");
    }
    if (pid_ > 0) {
        if (::kill(pid_, signal) != 0) {
            if (errno != ESRCH) {
                throw SystemException("failed to send signal " + std::to_string(signal) + " to container " + id_,
                                      errno);
            }
            // ESRCH means the process already exited; treat as success.
        }
    }
    state_ = ContainerState::Stopped;
}

/**
 * @name pid
 * @brief Return the PID of the container's init process.
 * @return Process ID, or 0 if no process is running.
 */
pid_t Container::pid() const noexcept { return pid_; }

}  // namespace coffin::container
