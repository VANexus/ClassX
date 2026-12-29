---
name: SOCL-X
description: 广东财经大学选课助手的日夜界面与交互规范
colors:
  primary: "#0668df"
  primary-dark: "#1068db"
  primary-fg: "white"
  accent-ink: "#005cc8"
  accent-ink-dark: "#86c3ff"
  accent-soft: "rgb(0 107 238 / .095)"
  accent-soft-dark: "rgb(84 161 255 / .16)"
  ok-ink: "#087553"
  ok-ink-dark: "#64e4b0"
  warn-ink: "#965009"
  warn-ink-dark: "#ffbf7e"
  danger-ink: "#bd2e3e"
  danger-ink-dark: "#ff98a2"
  text-primary: "#14243b"
  text-primary-dark: "#f5f8ff"
  text-secondary: "#45576d"
  text-secondary-dark: "#c0cee1"
  glass: "rgb(254 255 255 / .74)"
  glass-dark: "rgb(21 34 54 / .78)"
  control: "rgb(255 255 255 / .77)"
  control-dark: "rgb(66 85 110 / .47)"
typography:
  headline:
    fontFamily: '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif'
    fontSize: "29px"
    fontWeight: 680
    letterSpacing: "-.028em"
    lineHeight: 1.32
  body:
    fontFamily: '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif'
    fontSize: "15px"
    fontWeight: 400
    lineHeight: 1.55
  button:
    fontFamily: '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", "PingFang SC", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif'
    fontSize: "14px"
    fontWeight: 570
    lineHeight: 1.4
rounded:
  badge: "6px"
  cell: "8px"
  field: "12px"
  button: "13px"
  nav: "14px"
  panel-mobile: "19px"
  panel: "24px"
spacing:
  inline: "8px"
  group: "16px"
  stack: "20px"
  workspace: "36px"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primary-fg}"
    typography: "{typography.button}"
    rounded: "{rounded.button}"
    padding: "9px 16px"
  button-default:
    backgroundColor: "{colors.control}"
    textColor: "{colors.text-primary}"
    rounded: "{rounded.button}"
    padding: "9px 16px"
  button-quiet:
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.button}"
    padding: "9px 16px"
  button-danger:
    textColor: "{colors.danger-ink}"
    rounded: "{rounded.button}"
    padding: "9px 16px"
  field:
    backgroundColor: "{colors.control}"
    rounded: "{rounded.field}"
    padding: "9px 12px"
  nav-current:
    backgroundColor: "{colors.accent-soft}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.nav}"
    padding: "10px 15px"
  rank-first:
    backgroundColor: "{colors.accent-soft}"
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.badge}"
    padding: "3px 7px"
  glass-panel:
    backgroundColor: "{colors.glass}"
    rounded: "{rounded.panel}"
  timetable-cell:
    textColor: "{colors.accent-ink}"
    rounded: "{rounded.cell}"
    padding: "5px 4px"
---

# SOCL-X 设计系统

## Overview

**日夜湖景与磨砂玻璃**

登录页在清晰的山湖背景上居中放置表单。登录后保留同一片湖景，压低背景对比度，让学生先看清开抢时间和任务状态。

- 玻璃面板划分工作区，细线分隔同类记录。
- 主要操作用蓝底白字，当前项用浅色衬底和强调色文字。
- 时间、余量、任务结果分别标明含义。

## Colors

[全局样式](app/globals.css) 定义语义色。上方带 `-dark` 的值记录深色主题，组件始终引用同名基础变量。外观可选浅色、深色或跟随系统。[根布局](app/layout.tsx) 在首屏绘制前解析偏好，用 `data-appearance` 标明选择，`data-theme` 标明生效主题。

周课表用绿、蓝、橙、红分别标记已选、志愿、备选和冲突。预览带虚线边框。冲突另写明关联课程，避免只靠颜色判断。

## Typography

中文正文使用系统无衬线字体。页面标题在手机上缩至 24px，分区标题一般为 18–19px，课程名为 15–16px，教师、节次与余量为 12–13px。倒计时和表格数字等宽，日志原文用等宽字体。

## Layout

- **任务中心**通常最宽 1360px。倒计时在上，任务列表和详情在下。宽度不超过 800px 时，列表移到详情上方。
- **选课工作台**最宽 1760px。桌面工作台高度跟随浏览器可视区域，标题与导航保持可见。左栏课程列表单独滚动，右栏课表与任务编排共用一个滚动区域。宽度不超过 940px 时改为单栏，目录下方用分段控件切换课表与编排。
- **导航**在宽屏吸顶。宽度不超过 760px 时，顶部保留品牌、外观和账户，页面导航移到底部，正文两侧留 16px，底部预留导航和安全区空间。

## Elevation & Depth

登录面板模糊背景 34px。进入工作区后，湖景先覆盖渐变并模糊 15px，再以 24px 背景模糊、细亮边和柔和阴影勾勒面板。确认弹窗使用实色底。开启减少透明效果时，主要面板与导航改用实色底。

## Shapes

面板圆角大于控件，控件圆角大于课表格子。重复的教学班共用一个面板。每行右侧的「加入志愿」用胶囊形按钮，首选和备选用小圆角标签。

## Components

- **登录**用分段控件切换教务账号和会话登录，首次登录可展开邀请码。登录成功进入任务中心。
- **任务中心**优先显示下一次定时任务。时间未公布时显示「时间待定」。校时、启用和教务确认分别反馈。
- **志愿与课表**支持拖动或用上下按钮调整顺序。同组备选可叠放，互不计冲突。点击课表中的课程查看教师、教室和周次。核对时区分保存草稿与启用任务。
- **交互反馈**用焦点环标明键盘位置，输入框聚焦时描蓝边。按下按钮轻微缩小，开启减少动态效果时取消过渡。

## Do's and Don'ts

- 保留「已加入」和「教务已选」的文字区别。
- 个人课表同步失败时，说明当前数据来源和冲突检查范围。
- 不用余量、倒计时结束或已提交推断选课成功。
- 不为每行课程单独叠加玻璃和投影。
