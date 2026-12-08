package consul

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hashicorp/consul/api"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/netx"
	"github.com/zeromicro/go-zero/core/proc"
)

// RegisterService register service to consul
func RegisterService(listenOn string, c Conf) error {
	pubListenOn := figureOutListenOn(listenOn)

	host, ports, err := net.SplitHostPort(pubListenOn)
	if err != nil {
		return fmt.Errorf("failed parsing address error: %v", err)
	}
	port, _ := strconv.ParseUint(ports, 10, 16)

	client, err := api.NewClient(&api.Config{Scheme: "http", Address: c.Host, Token: c.Token})
	if err != nil {
		return fmt.Errorf("create consul client error: %v", err)
	}
	// 服务节点的名称
	serviceID := fmt.Sprintf("%s-%s-%d", c.Key, host, port)

	if c.TTL <= 0 {
		c.TTL = 20
	}

	ttl := fmt.Sprintf("%ds", c.TTL)
	expiredTTL := fmt.Sprintf("%ds", c.TTL*3)

	reg := &api.AgentServiceRegistration{
		ID:      serviceID, // 服务节点的名称
		Name:    c.Key,     // 服务名称
		Tags:    c.Tag,     // tag，可以为空
		Meta:    c.Meta,    // meta， 可以为空
		Port:    int(port), // 服务端口
		Address: host,      // 服务 IP
		Checks: []*api.AgentServiceCheck{ // 健康检查
			{
				CheckID:                        serviceID, // 服务节点的名称
				TTL:                            ttl,       // 健康检查间隔
				Status:                         "passing",
				DeregisterCriticalServiceAfter: expiredTTL, // 注销时间，相当于过期时间
			},
		},
	}

	if err := client.Agent().ServiceRegister(reg); err != nil {
		return fmt.Errorf("initial register service '%s' host to consul error: %s", c.Key, err.Error())
	}

	// initial register service check
	check := api.AgentServiceCheck{TTL: ttl, Status: "passing", DeregisterCriticalServiceAfter: expiredTTL}
	err = client.Agent().CheckRegister(&api.AgentCheckRegistration{ID: serviceID, Name: c.Key, ServiceID: serviceID, AgentServiceCheck: check})
	if err != nil {
		return fmt.Errorf("initial register service check to consul error: %s", err.Error())
	}

	ttlTicker := time.Duration(c.TTL-1) * time.Second
	if ttlTicker < time.Second {
		ttlTicker = time.Second
	}
	// routine to update ttl
	go func() {
		ticker := time.NewTicker(ttlTicker)
		defer ticker.Stop()

		reRegisterBackoff := reRegisterInitialBackoff
		var nextReRegister time.Time
		for {
			<-ticker.C
			err := client.Agent().UpdateTTL(serviceID, "", "passing")
			logx.Info("update ttl")
			if err == nil {
				reRegisterBackoff = reRegisterInitialBackoff
				nextReRegister = time.Time{}
				continue
			}

			logx.Errorf("update ttl of service error: %v", err)
			if !isCheckMissing(err) {
				continue
			}
			// Consul may deregister the service when its TTL check stays critical
			// longer than DeregisterCriticalServiceAfter. Re-register the service
			// (including its checks) so the instance can recover without a restart.
			if time.Now().Before(nextReRegister) {
				continue
			}
			if registerErr := client.Agent().ServiceRegister(reg); registerErr != nil {
				logx.Errorf("re-register service after ttl check lost failed: %v (retry in %s)", registerErr, reRegisterBackoff)
				nextReRegister = time.Now().Add(reRegisterBackoff)
				reRegisterBackoff = nextReRegisterBackoff(reRegisterBackoff)
				continue
			}
			reRegisterBackoff = reRegisterInitialBackoff
			nextReRegister = time.Time{}
			logx.Infof("re-registered service after ttl check lost: %s", serviceID)
		}
	}()
	// consul deregister
	proc.AddShutdownListener(func() {
		err := client.Agent().ServiceDeregister(serviceID)
		if err != nil {
			logx.Info("deregister service error: ", err.Error())
		}
		logx.Info("deregistered service from consul server.")
	})

	return nil
}

const (
	reRegisterInitialBackoff = time.Second
	reRegisterMaxBackoff     = 30 * time.Second
)

func nextReRegisterBackoff(current time.Duration) time.Duration {
	next := current * 2
	if next > reRegisterMaxBackoff {
		return reRegisterMaxBackoff
	}
	return next
}

func isCheckMissing(err error) bool {
	if err == nil {
		return false
	}

	var statusErr api.StatusError
	if errors.As(err, &statusErr) && statusErr.Code == http.StatusNotFound {
		return true
	}
	var statusErrPtr *api.StatusError
	if errors.As(err, &statusErrPtr) && statusErrPtr != nil && statusErrPtr.Code == http.StatusNotFound {
		return true
	}

	msg := err.Error()
	return strings.Contains(msg, "Unknown check ID") ||
		strings.Contains(msg, "does not have associated TTL") ||
		strings.Contains(msg, "Unknown service ID")
}

func figureOutListenOn(listenOn string) string {
	fields := strings.Split(listenOn, ":")
	if len(fields) == 0 {
		return listenOn
	}

	host := fields[0]
	if len(host) > 0 && host != allEths {
		return listenOn
	}

	ip := os.Getenv(envPodIP)
	if len(ip) == 0 {
		ip = netx.InternalIp()
	}
	if len(ip) == 0 {
		return listenOn
	}

	return strings.Join(append([]string{ip}, fields[1:]...), ":")
}
