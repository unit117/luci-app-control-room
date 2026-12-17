# OpenWrt SDK package. Requires Go >= 1.23 on the SDK host's PATH.
include $(TOPDIR)/rules.mk

PKG_NAME:=luci-app-control-room
PKG_VERSION:=2.0.0~rc1
PKG_RELEASE:=1
PKG_LICENSE:=MIT
PKG_LICENSE_FILES:=LICENSE

include $(INCLUDE_DIR)/package.mk

define Package/$(PKG_NAME)
  SECTION:=luci
  CATEGORY:=LuCI
  SUBMENU:=3. Applications
  TITLE:=Control Room for Mihomo
  DEPENDS:=@(aarch64||x86_64) +luci-base +rpcd +uci +ca-bundle
endef

define Package/$(PKG_NAME)/conffiles
/etc/config/controlroom
endef

define Build/Prepare
	$(INSTALL_DIR) $(PKG_BUILD_DIR)
	$(CP) ./go.mod ./backend ./LICENSE $(PKG_BUILD_DIR)/
endef

define Build/Compile
	cd $(PKG_BUILD_DIR) && \
		GOOS=linux GOARCH=$(if $(filter aarch64,$(ARCH)),arm64,amd64) \
		CGO_ENABLED=0 GOWORK=off GOPROXY=off GOTOOLCHAIN=local \
		go build -trimpath -buildvcs=false -mod=readonly \
		-ldflags='-s -w -buildid=' -o controlroom ./backend
endef

define Package/$(PKG_NAME)/install
	$(INSTALL_DIR) $(1)/etc/config $(1)/etc/init.d $(1)/usr/libexec/rpcd
	$(INSTALL_DIR) $(1)/usr/share/luci/menu.d $(1)/usr/share/rpcd/acl.d
	$(INSTALL_DIR) $(1)/usr/share/licenses/$(PKG_NAME)
	$(INSTALL_DIR) $(1)/www/luci-static/resources/view
	$(INSTALL_DIR) -m 0700 $(1)/etc/controlroom
	$(INSTALL_CONF) ./packaging/config $(1)/etc/config/controlroom
	$(INSTALL_BIN) ./packaging/init $(1)/etc/init.d/controlroom
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/controlroom $(1)/usr/libexec/rpcd/controlroom
	$(INSTALL_DATA) ./packaging/menu.json $(1)/usr/share/luci/menu.d/$(PKG_NAME).json
	$(INSTALL_DATA) ./packaging/acl.json $(1)/usr/share/rpcd/acl.d/$(PKG_NAME).json
	$(INSTALL_DATA) ./LICENSE $(1)/usr/share/licenses/$(PKG_NAME)/LICENSE
	$(INSTALL_DATA) ./ui/control-room.js $(1)/www/luci-static/resources/view/control-room.js
endef

# The SDK's default hooks handle procd and run this snippet on the router.
define Package/$(PKG_NAME)/postinst
#!/bin/sh
[ -z "$$IPKG_INSTROOT" ] || exit 0
rm -f /tmp/luci-indexcache /tmp/luci-indexcache.*.json
/etc/init.d/rpcd reload
endef

Package/$(PKG_NAME)/postrm = $(Package/$(PKG_NAME)/postinst)

$(eval $(call BuildPackage,$(PKG_NAME)))
