#!/bin/bash
# Check Zap.app as users receive it (gnui-package.sh runs it):
#
#   packaging/macos/gnui-verify.sh dist/Zap.app
#
# The Info.plist keys upstream's bundle has (usage strings, version,
# category, copyright, minimum macOS) plus the URL types; the login agent;
# the two bundled C libraries (libsqlcipher.dylib, libzfwebp.dylib) in
# Frameworks, each signed by the app's signer, hardened, named
# @rpath/<file> and linking only system libraries; the licences; the icon; no
# stray files; arm64 only; the hardened runtime and the entitlements;
# codesign's strict verification. Prints the sizes and Gatekeeper's verdict, which
# rejects anything but a notarized Developer ID build (reported, not failed).
set -euo pipefail

app="${1:?usage: $0 path/to/Zap.app}"
app="${app%/}"
root="$(cd "$(dirname "$0")/../.." && pwd)"
config="$root/gnui/gnui.json"
temporary="$(mktemp -d)"
trap 'rm -rf "$temporary"' EXIT

codesign --verify --deep --strict --verbose=2 "$app"
exe="$app/Contents/MacOS/zapfast"
# The bundled C libraries, loaded with purego (docs/go-backend/PLAN.md).
go_libs=(libsqlcipher.dylib libzfwebp.dylib)
frameworks=()
for name in "${go_libs[@]}"; do
    frameworks+=("$app/Contents/Frameworks/$name")
done
for binary in "$exe" "${frameworks[@]}"; do
    archs="$(lipo -archs "$binary")"
    if [ "$archs" != arm64 ]; then
        echo "$binary: architectures $archs, want arm64 only" >&2
        exit 1
    fi
    codesign --verify --strict "$binary"
    codesign --display --verbose=4 "$binary" > "$temporary/$(basename "$binary").sig" 2>&1
done
codesign --display --entitlements - --xml "$app" > "$temporary/entitlements.plist" 2>/dev/null
for binary in "${frameworks[@]}"; do
    name="$(basename "$binary")"
    otool -D "$binary" | sed -n 2p > "$temporary/$name.install-name"
    otool -L "$binary" | tail -n +2 | awk '{print $1}' > "$temporary/$name.links"
done

python3 - "$app" "$config" "$temporary" <<'PY'
import json
import os
import plistlib
import sys

app, config_path, tmp = sys.argv[1:4]
contents = os.path.join(app, "Contents")
with open(config_path, encoding="utf-8") as f:
    config = json.load(f)
with open(os.path.join(contents, "Info.plist"), "rb") as f:
    info = plistlib.load(f)
with open(os.path.join(tmp, "entitlements.plist"), "rb") as f:
    entitlements = plistlib.load(f)
failures = []

def check(ok, message):
    if not ok:
        failures.append(message)

app_id = config["id"]
version = config["version"]
expected = {
    "CFBundleIdentifier": app_id,
    "CFBundleName": config.get("displayName", config["name"]),
    "CFBundleDisplayName": config.get("displayName", config["name"]),
    "CFBundleExecutable": "zapfast",
    "CFBundlePackageType": "APPL",
    "CFBundleShortVersionString": version,
    "CFBundleVersion": config.get("build", version),
    "LSApplicationCategoryType": "public.app-category.social-networking",
    "NSHighResolutionCapable": True,
}
for key, value in expected.items():
    check(info.get(key) == value, f"Info.plist {key} is {info.get(key)!r}, want {value!r}")
check(info.get("LSMinimumSystemVersion", "") >= "14", f"LSMinimumSystemVersion {info.get('LSMinimumSystemVersion')!r}")
check("Not affiliated with WhatsApp or Meta" in info.get("NSHumanReadableCopyright", ""), "Info.plist has no copyright line")
for key, text in config["usage"].items():
    check(info.get(key) == text, f"Info.plist {key} is {info.get(key)!r}")
for key in ("NSMicrophoneUsageDescription", "NSCameraUsageDescription", "NSLocationUsageDescription"):
    check(info.get(key, "").strip() != "", f"Info.plist is missing {key}")
schemes = [s for t in info.get("CFBundleURLTypes", []) for s in t.get("CFBundleURLSchemes", [])]
check(schemes == ["whatsapp", "wa"], f"URL schemes {schemes}, want whatsapp and wa")

for key in ("com.apple.security.device.audio-input", "com.apple.security.device.camera"):
    check(entitlements.get(key) is True, f"the signed app is missing {key}")

# The login item: SMAppService's agent, generated from the id in use.
label = f"{app_id}.autostart"
agent_path = os.path.join(contents, "Library", "LaunchAgents", label + ".plist")
if os.path.isfile(agent_path):
    with open(agent_path, "rb") as f:
        agent = plistlib.load(f)
    check(agent.get("Label") == label, f"agent label {agent.get('Label')!r}")
    check(agent.get("BundleProgram") == "Contents/MacOS/zapfast", f"agent program {agent.get('BundleProgram')!r}")
    check(agent.get("ProgramArguments") == ["zapfast", "--start-hidden"], f"agent arguments {agent.get('ProgramArguments')!r}")
    check(agent.get("AssociatedBundleIdentifiers") == [app_id], f"agent bundle {agent.get('AssociatedBundleIdentifiers')!r}")
    check(agent.get("RunAtLoad") is True and agent.get("LimitLoadToSessionType") == "Aqua", "agent must run at load in the Aqua session")
else:
    failures.append(f"no login agent at {agent_path}")

# The icon.
icon = os.path.join(contents, "Resources", info.get("CFBundleIconFile", "") + ".icns")
check(os.path.isfile(icon) and os.path.getsize(icon) > 0, f"no icon at {icon}")

# Every file in the bundle is one of these.
allowed = {
    "Info.plist",
    "MacOS/zapfast",
    "Frameworks/libsqlcipher.dylib",
    "Frameworks/libzfwebp.dylib",
    f"Library/LaunchAgents/{label}.plist",
    "Resources/" + os.path.basename(icon),
    "Resources/COPYING",  # GPL-3.0: the app's licence
    "Resources/LICENSE",  # the notice of the licence, and upstream's MIT notice
    "Resources/THIRD-PARTY-NOTICES.md",
    "Resources/build-manifest.json",  # the build's identity (scripts/gnui/release_identity.py)
    "_CodeSignature/CodeResources",
}
found = set()
for directory, dirs, files in os.walk(contents):
    for name in files + [d for d in dirs if os.path.islink(os.path.join(directory, d))]:
        found.add(os.path.relpath(os.path.join(directory, name), contents))
# A notarized bundle carries its stapled ticket at Contents/CodeResources.
found.discard("CodeResources")
check(found == allowed, f"bundle files: stray {sorted(found - allowed)}, missing {sorted(allowed - found)}")
check(sorted(os.listdir(app)) == ["Contents"], f"stray entries beside Contents: {sorted(os.listdir(app))}")

# The build manifest names the bundle's libraries.
manifest_path = os.path.join(contents, "Resources", "build-manifest.json")
if os.path.isfile(manifest_path):
    with open(manifest_path, encoding="utf-8") as source:
        manifest = json.load(source)
    check(manifest.get("schema") == "zap.build/v1", f"build-manifest.json: schema {manifest.get('schema')!r}")
    named = sorted(lib.get("name", "") for lib in manifest.get("nativeLibs", []))
    shipped = sorted(os.listdir(os.path.join(contents, "Frameworks")))
    check(named == shipped, f"build-manifest.json names libraries {named}, the bundle has {shipped}")

# The libraries: signed by the app's signer, hardened, loaded through their
# rpath names.
def signature(name):
    fields = {}
    with open(os.path.join(tmp, name + ".sig"), encoding="utf-8") as f:
        for line in f:
            key, sep, value = line.rstrip("\n").partition("=")
            if sep:
                fields.setdefault(key, value)
    return fields

exe_sig = signature("zapfast")
libs = {name: signature(name) for name in ("libsqlcipher.dylib", "libzfwebp.dylib")}
# Only a signer without a Team ID (gnui-dev) needs library validation off to
# load the libraries under the hardened runtime; a Developer ID build must not
# carry the exception.
wanted = dict(config["entitlements"])
if exe_sig.get("TeamIdentifier", "not set") == "not set":
    wanted["com.apple.security.cs.disable-library-validation"] = True
check(entitlements == wanted, f"entitlements {entitlements}, want {wanted}")
for name, sig in libs.items():
    check(exe_sig.get("Authority") == sig.get("Authority"), f"{name} signed by {sig.get('Authority')!r}, app by {exe_sig.get('Authority')!r}")
    check(exe_sig.get("TeamIdentifier") == sig.get("TeamIdentifier"), f"{name} and the app have different Team IDs")
for name, sig in [("app", exe_sig)] + list(libs.items()):
    check("runtime" in sig.get("CodeDirectory v", ""), f"the {name} is not signed with the hardened runtime")
    check(sig.get("Signature") != "adhoc", f"the {name} is signed ad-hoc")
for name in libs:
    with open(os.path.join(tmp, name + ".install-name"), encoding="utf-8") as f:
        check(f.read().strip() == f"@rpath/{name}", f"{name}'s install name is not @rpath/{name}")
# The libraries see every key and message: they link only the system's
# libraries (and name themselves).
for name in ("libsqlcipher.dylib", "libzfwebp.dylib"):
    with open(os.path.join(tmp, name + ".links"), encoding="utf-8") as f:
        links = [line.strip() for line in f if line.strip()]
    stray = [l for l in links if l != f"@rpath/{name}" and not l.startswith(("/usr/lib/", "/System/Library/"))]
    check(not stray, f"{name} links {stray}: only system libraries are allowed")

if failures:
    sys.exit("\n".join(["The bundle fails its checks:"] + failures))
print(f"Verified {app}: {app_id} {version}, signed by {exe_sig.get('Authority', 'ad-hoc')} (Team ID {exe_sig.get('TeamIdentifier')}), hardened runtime")
PY

# Sizes: the plan's budget is a Go executable under 10 MB.
exe_bytes="$(stat -f %z "$exe")"
go_lib_bytes=0
for name in "${go_libs[@]}"; do
    go_lib_bytes=$((go_lib_bytes + $(stat -f %z "$app/Contents/Frameworks/$name")))
done
bundle_kib="$(du -sk "$app" | cut -f1)"
printf 'sizes: executable %s B (%.1f MiB), libraries %s B (%.1f MiB), bundle %s KiB on disk (%.1f MiB)\n' \
    "$exe_bytes" "$(echo "$exe_bytes / 1048576" | bc -l)" \
    "$go_lib_bytes" "$(echo "$go_lib_bytes / 1048576" | bc -l)" \
    "$bundle_kib" "$(echo "$bundle_kib / 1024" | bc -l)"
if [ "$exe_bytes" -ge 10000000 ]; then
    echo "note: the executable is over the 10 MB budget"
fi

# Gatekeeper: only a notarized Developer ID build passes.
echo "spctl --assess:"
spctl --assess --type execute -vv "$app" 2>&1 | sed 's/^/  /' || true
