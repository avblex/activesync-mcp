# activesync-mcp — быстрая установка

## Скачивание готового бинарника

Готовые бинарники для Linux, macOS и Windows доступны в 
[GitHub Releases](https://github.com/avblex/activesync-mcp/releases).

Каждый релиз содержит:
- `activesync-mcp-vX.Y.Z-linux-amd64` — Linux x86_64
- `activesync-mcp-vX.Y.Z-linux-arm64` — Linux ARM64
- `activesync-mcp-vX.Y.Z-darwin-amd64` — macOS Intel
- `activesync-mcp-vX.Y.Z-darwin-arm64` — macOS Apple Silicon
- `activesync-mcp-vX.Y.Z-windows-amd64.exe` — Windows x86_64

**Linux / macOS:**

```sh
# Скачайте (замените vX.Y.Z на актуальный тег релиза)
curl -L -o activesync-mcp \
  https://github.com/avblex/activesync-mcp/releases/download/vX.Y.Z/activesync-mcp-vX.Y.Z-linux-amd64

# Сделайте исполняемым и переместите в PATH
chmod +x activesync-mcp
sudo mv activesync-mcp /usr/local/bin/

# Проверьте
activesync-mcp version
```

**Windows:**

1. Скачайте `activesync-mcp-vX.Y.Z-windows-amd64.exe` со 
   [страницы релизов](https://github.com/avblex/activesync-mcp/releases)
2. Переименуйте в `activesync-mcp.exe` (опционально)
3. Добавьте в PATH или поместите в директорию на PATH 
   (например, `C:\Users\YourName\bin\`)
4. Проверьте: `activesync-mcp version`

## Установка и настройка

1. Распакуйте бинарник `activesync-mcp` (на Windows — `activesync-mcp.exe`)
   в удобное место, если ещё не сделали этого при скачивании:
   - Windows: `%USERPROFILE%\go\bin\` (создайте папку, если её нет)
   - Linux/macOS: `~/.local/bin/` (создайте папку, если её нет, и не забудьте `chmod +x`)

   **Добавьте в PATH**, если этой папки там ещё нет:
   - Windows: Панель управления → Система → Дополнительные параметры → 
     Переменные среды → Path → Изменить → Создать → укажите путь к папке
   - Linux/macOS (bash/zsh): добавьте в `~/.bashrc` или `~/.zshrc`:
     ```sh
     export PATH="$HOME/.local/bin:$PATH"
     ```
     Затем выполните `source ~/.bashrc` (или `source ~/.zshrc`)

2. Создайте конфиг и сохраните пароль (интерактивный мастер):

   ```
   activesync-mcp setup
   ```

   Мастер найдёт EAS-endpoint, спросит пароль и сохранит его в системное
   хранилище (Windows: Credential Manager; Linux: Secret Service / GNOME
   Keyring; macOS: Keychain), затем запишет конфиг:
   - Windows: `%APPDATA%\activesync-mcp\config.toml`
   - Linux: `~/.config/activesync-mcp/config.toml`
   - macOS: `~/Library/Application Support/activesync-mcp/config.toml`

   Пример конфига (если не хотите запускать мастер): `config.example.toml`
   из этого архива — скопируйте по пути выше и заполните. На Linux без
  окружения с D-Bus (нет Secret Service, например WSL без gnome-keyring)
   замените блок `secret = { keyring_* }` на командный источник:
   `secret = { command = ["cat", "/путь/к/passfile"] }`.

3. Проверьте подключение:

   ```
   activesync-mcp doctor
   ```

4. Подключите к MCP-клиенту (Claude Desktop, Claude Code и т. п.):

   ```json
   { "mcpServers": { "activesync": {
       "command": "<полный путь к activesync-mcp>",
       "args": ["serve"] } } }
   ```

   Claude Code: `claude mcp add --scope user activesync <путь>/activesync-mcp serve`

Подробнее о сборке из исходников и типовых проблемах — WINDOWS_INSTALL.md
в репозитории (раздел «Если что-то не проходит» применим ко всем ОС).
