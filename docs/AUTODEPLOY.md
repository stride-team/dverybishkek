# Автопубликация GAUS на Stride

После push в main GitHub Actions запускает проверку Docker Compose в gaus-ci-deploy.yml. Сервер раз в минуту сверяет main с последним успешным релизом. Если есть изменения, он проверяет статус запуска push для точного SHA через публичный API GitHub. При нескольких быстрых пушах публикуется только актуальная версия. Неудачный или пропущенный CI блокирует публикацию. После исправления достаточно нового push или повторного запуска упавшей проверки.

На сервере gaus312-autodeploy.timer запускает gaus312-autodeploy.service и /opt/gaus312/autodeploy.sh. Скрипт вызывает /opt/gaus312/deploy.sh с проверенным SHA. Внутри блокировки deploy.lock релиз сверяет SHA с origin/main и допускает только fast-forward. После сборки, запуска контейнеров и проверки главной и каталога версия записывается в /opt/gaus312/deployed.sha. При сбое она не меняется, таймер повторяет попытку. Ручной запуск deploy.sh без аргументов остаётся доступен администратору.

Проверка на сервере

    systemctl status gaus312-autodeploy.timer
    journalctl -u gaus312-autodeploy.service -n 60
    cat /opt/gaus312/deployed.sha

Для паузы выполните systemctl disable --now gaus312-autodeploy.timer, для возобновления — systemctl enable --now gaus312-autodeploy.timer. Уже начатая сборка завершается отдельно.

Переменная GAUS_AUTODEPLOY_ENABLED относится к альтернативной схеме через SSH в Actions. На Stride оставьте её выключенной, чтобы избежать двойной публикации. Скрипт scripts/gaus-release с путём /srv/gaus для текущего окружения не используется.