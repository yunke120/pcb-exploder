# PCB 爆炸图查看器（Go 版）

解析 ODB++ 数据，将各层以 3D 爆炸图 / 平面展开形式呈现，支持网络高亮、双网最小间距计算，
并导出 1:1 实际尺寸的矢量 PDF 图纸（印制板图 / 组件图）与技术要求清单。

**Go 1.20 + Vue 3** 版本 —— 替代原 Electron 22 方案（`D:\007-repos\pcb-exploder`）。
Go 1.20 是最后一个支持 Windows 7 的 Go 版本；单个原生 exe（约 9MB）内嵌前端静态资源，
替代 82MB 的 Electron 运行时。

## 架构

```
┌──────────────────────────────────────────────┐
│ pcb-exploder-go.exe（单文件，go:embed 前端）  │
│  ├─ internal/odb      ODB++ 解析 + 网络重建   │
│  ├─ internal/config   pdf-config.json 边距配置│
│  ├─ internal/server   REST API + 静态托管     │
│  └─ web/dist          Vue 3 构建产物（内嵌）  │
└──────────────────────────────────────────────┘
        ▲ REST: /api/odb/parse  /api/config/margins
┌──────────────────────────────────────────────┐
│ 系统浏览器（Win7 需 Chrome/Edge 109，WebGL2） │
│  Vue 3 + three.js：纹理渲染、网络高亮、        │
│  间距计算、PDF 导出（复用原版纯 TS 模块）      │
└──────────────────────────────────────────────┘
```

职责划分与原版的一致性：

| 逻辑 | 原版（React/Electron） | Go 版 |
|---|---|---|
| zip 解压 + ODB++ 解析 | 前端 jszip + `src/lib/odb.ts` | **Go `internal/odb`（直译移植）** |
| 并查集网络重建 | `odb.ts computeOdbNets` | **Go `internal/odb/nets.go`** |
| 层纹理渲染 | Canvas2D → three.js | 前端 `web/src/lib/render.ts`（原样抽出） |
| 最小间距 / 网络高亮 | `src/lib/spacing.ts` | 前端原样复用 |
| 矢量 PDF 组装 | `src/lib/pdfExport.ts`（手写字节级） | 前端原样复用（零改动） |
| pdf-config.json | Electron 主进程 | Go `internal/config`（同查找顺序/自动生成） |
| UI | React 组件 | Vue 3 SFC（1:1 交互对应） |

## 构建与运行

依赖：Go ≥1.20（在 Win7 上运行必须恰好 1.20.x）、Node ≥18。

### 打包发布（x64 + x86）

```cmd
dist.cmd 0.1.0        :: 版本号可省略，默认 0.1.0
```

脚本会先构建前端，再交叉编译出两个**单文件 exe**（均内嵌前端、`-s -w` 裁剪、注入版本号）：

```
release\PCB-Exploder-0.1.0-win7-x64.exe   （约 6.5MB，PE32+ / x86-64）
release\PCB-Exploder-0.1.0-win7-x86.exe   （约 6.4MB，PE32 / i386，供 32 位 Win7）
```

拷贝到目标机即可运行；首次运行会在 exe 旁生成可编辑的 `pdf-config.json`。
注意 `.cmd` 脚本本身保持纯 ASCII——中文注释会被 GBK 代码页的 cmd.exe 读成乱码。

### 开发运行

```bash
# 1. 构建前端
cd web
npm install        # 走 npmmirror（见 .npmrc）
npm run build

# 2. 编译单文件 exe（内嵌 web/dist）
cd ..
go build -o pcb-exploder-go.exe .

# 3. 运行：启动本地服务并自动打开系统浏览器
./pcb-exploder-go.exe
# 默认监听 127.0.0.1:5013（被占用时自动向后探测）；可选参数：
#   -port 5013     指定精确端口
#   -host 0.0.0.0  允许局域网访问（默认仅本机）
#   -no-browser    不自动打开浏览器
```

前端开发模式：`cd web && npm run dev`（Vite 代理 `/api` 到 `127.0.0.1:5013`，
同时运行 `go run . -no-browser`）。

## PCB DRC 审查（第一阶段）

启动程序后，点击顶部 DRC 审查，或直接访问 /drc（端口以启动日志为准）。

- 输入：Altium Designer 导出的 ODB++ ZIP。
- 当前检查：ODB++ 跨层短路、同层物理连通区域网名冲突、配置启用后的直线/圆弧走线最小线宽，以及焊盘（含旋转/镜像）、正极性铺铜面（含内孔）与焊盘/直线/圆弧/铺铜面之间的异网最小铜间距。铺铜面边界直接使用 ODB++ S/OB/OS/OE 解析得到的多边形；内孔按偶奇填充规则作为非铜区域处理。焊盘圆弧轮廓和走线圆弧仍采用离散折线近似。
- 规则文件：config/drc-rules.company.json。便携发布时位于 exe 同级 config 目录；修改后重新执行审查即可，无需重新编译。
- minTrackWidthMm、minClearanceMm 单位均为 mm。默认 0（关闭数值阈值检查），因为必须由企业规范/电压等级/绝缘条件提供依据，系统不会臆造高压板安全限值。
- 当前覆盖：正极性铜层网络冲突/异网间距/线宽；负极性铜区布尔重建及 PLN FID L 部分网络归属；已归属负片铜区的同层间距和冲突；铜到板边/开槽间距；圆形钻孔/槽孔孔环、孔到铜和孔到孔间距；阻焊扩展/阻焊桥宽度；已解析丝印几何到阻焊开窗间距；可选 IPC-2221 载流线宽估算；配置爬电距离的二维直线下界筛查。未归属负片区域会跳过网相关检查并产生覆盖警告。

规则数值应按企业规范、网络电压等级、铜厚、材料和制造能力确定；示例值不能直接作为设计放行限值。

## 正确性对齐（golden 测试）

Go 解析器与原 TS 解析器（原仓库 commit 83c4ee8）做过**全量 JSON 深比较对齐**：
几何、符号表、网络索引（primitiveIdxs）、GBK 网名、VB/板框完全一致。
golden 基准与样例数据含用户板卡信息，不入 git；本地生成与运行方式：

```bash
# 把样例放到 fixtures/odb.zip，然后：
cd web
npx esbuild scripts/gen-golden.ts --bundle --platform=node --format=esm \
  --external:three --external:jszip --outfile=scripts/gen-golden.bundle.mjs
node scripts/gen-golden.bundle.mjs   # 生成 fixtures/golden.json
cd .. && go test ./internal/odb/...  # 对齐测试（无 fixtures 时自动跳过）
```

移植中对齐过的隐式约定：英寸×25.4/mil×0.0254→mm、UTF-8 严格解码失败回退 GBK、
`#Layer_Color` 的 0xBBGGRR 字节序、层名 `comp_+bot` 中 `+` 在 TS 正则里的量词语义
（决定 21 层还是 23 层）、JS Map 插入序对网络众数/合成网名编号的影响、
`Math.round` 与 `Math.floor(x+0.5)` 的语义对齐等。

## 使用

1. 启动后把 **ODB++ 目录树**（或其 .zip）拖进窗口，各层自动解析并炸开；
2. 侧栏：图层显隐、爆炸间距、平面/爆炸切换、网络高亮（勾选 2 个网络可算最小间距）、
   导出 PDF（平面网格 / 每层一页）；
3. 「印制板图」= 全部铜箔层单色黑按叠层页序导出；「组件图」= 顶/底丝印（底面 V+B 镜像板面内容）；
4. 技术要求：解析后自动生成建议条目（基材/层数/外形尺寸/铜厚等，数值可改），勾选后一键复制；
5. PDF 四周留白：修改 **exe 旁的 `pdf-config.json`**（首次运行自动生成，单位 pt）。

## 已知限制（与原版一致）

- 仅支持 ODB++（不含 Gerber/Excellon）；不支持 step&repeat、attribute、drill 内容解析；
- CAD 图纸页（DWG/DXF，原 Electron 版新增）本次未移植；
- 单位换算沿用原版的样例约定（英寸/mil），未读取 ODB++ UNITS 记录；
- Win7 目标机需预装 Chrome/Edge 109+（最后支持 Win7 的浏览器版本，提供 WebGL2）。


### 网络类别规则（第一阶段新增）

企业规则文件支持按网络名称分配网络类别，并按类别设置线宽、最小铜间距及类别间间距矩阵：

- `netClassAssignments`：将 ODB++ 网络名称映射到类别。
- `netClasses`：配置类别级最小线宽、最小铜间距，以及工作电压、过电压类别、污染等级、材料组、海拔、绝缘类型、涂覆条件、设计电流、铜厚、温升、爬电距离和电气间隙等设计输入。
- `clearanceMatrix`：配置类别 A 与类别 B 之间的最小铜间距；双向配置时取较严格值。
- `creepageMatrix`：配置类别 A 与类别 B 之间的最小爬电距离（单位 mm）；单向配置即可对称生效，双向均配置时取较大值，适用于不同绝缘电压等级/功能类别之间的企业差异化要求。 对已声明工作电压的类别组合，若矩阵缺少对应值且双方类别均无默认爬电阈值，会输出配对覆盖 warning。
- 同一规则同时存在全局、按网络和按类别配置时，线宽/间距取适用约束中的最大值。

注意：全局/网络/网络类别最小线宽、铜间距、电气间隙和板边间距会参与几何判定。`minElectricalClearanceMm` 是企业手工配置的二维间距阈值，不会根据工作电压自动推导标准值；`minCreepageMm` 与 `creepageMatrix` 以欧氏直线下界产生风险 warning，并可附加板框/槽孔约束下的二维路径估算；该估算不代表完整三维表面路径或最终爬电合规判定。设计电流/铜厚/温升只有在网络类别显式设置 `currentSizingModel: "IPC-2221"` 时才用于估算最小线宽；该经验模型不等于热仿真，也不替代 IPC-2152。工作电压类别、材料组、污染等级、海拔、绝缘类型和涂覆条件仅作为企业规则上下文记录；缺少这些输入时会输出绝缘上下文覆盖 warning，系统仍不会自动推导 IEC 绝缘距离。温升和压降也尚未形成完整热设计结论。正极性层 P/N 布尔铜区重建及 round `thr`/`ths` 热隔离扇区已接入几何检查；其他热焊盘变体、最小辐条宽度与完整热连接验证仍有覆盖限制。


### Surface 轮廓精度

ODB++ Surface 解析保留每条 `OB` 轮廓的岛/孔类型，支持多岛、孔及嵌套轮廓；`OC` 圆弧按最大弦高误差 0.01 mm 离散为线段。非法半径或离散段数超限的轮廓会被标记为几何不完整，不参与相关 DRC 几何判定。


### 板框轮廓解析（负极性重建前置）

解析器保留 step `profile` 的真实轮廓集合（一个外岛及可选内孔），支持 `UNITS=MM/INCH`、`OB/OS/OC/OE` 和圆弧离散。缺失单位、开口轮廓、非法圆弧或不符合单岛规范的 profile 会标记为不完整。该轮廓已用于负极性铜布尔重建和板边/开槽间距检查；旧版 `Profile` 包围盒字段保持不变。


### 正极性铜层 P/N 布尔重建

正极性铜层一旦包含 N 极性图元，解析阶段会按 ODB++ feature 顺序执行 P 并集、N 差集，得到最终铜区，而不是把原始 P 图元直接当作最终铜箔。最终区域拆分为独立铜连通分量，并通过最终区域与原始正极性 feature 的几何交集，将 EDA/netlist 网名映射到铜分量；同一分量映射到多个网名时保留为网冲突。DRC 对重建后的分量执行异网铜间距、网冲突和板边检查，未能唯一归属网络的分量会输出覆盖 warning。由于被 N 图元裁剪后的走线局部线宽尚未反算，该类图层会明确输出线宽检查未覆盖 warning。重建使用多边形近似，不能替代真实 Altium ODB++ 样本回归。

### 负极性铜区重建（几何阶段）

负极性层按 ODB++ 语义先将图元 P/N 依序合成为层压材料图像，再以 step profile 减去层压材料得到铜区。布尔引擎采用纯 Go 的 Martinez-Rueda-Feito 多边形裁剪实现，源码与 MIT 许可证保存在 `third_party`，不需要 CGO 或运行时联网。圆弧、焊盘和走线会离散成多边形，因此重建结果会标记为近似。缺少完整 profile 或遇到不支持图元时不生成铜区。重建结果用于三维显示、板边间距和负极性层网络间距。网络归属通过 `SNT PLN` 的 `FID L` 与几何包含关系建立：只有唯一命中一个铜连通区域时才赋网；冲突、多区域命中和未命中均保留警告。未归属区域不参与网相关判定。


### EDA connectivity data

现在会解析 `steps/<step>/eda/data` 中的 `LYR/NET/SNT/FID` 记录、net 属性字典和 feature 引用。正极性铜层在 EDA FID 能完整覆盖所有正极性铜图元时，优先使用显式 FID 网络归属；映射不完整或索引不匹配时整层回退到原有 netlist seed 重建，避免混合两套来源。FID 的 feature index 使用原始 features 文件记录序号；文本和条码图元虽然暂不参与几何计算，但会保留序号空位，避免后续图元错位。负极性层使用 PLN 子网的 `FID L` 做保守几何归属；钻孔使用 `FID H` 补充镀铜孔网络识别。


### 铜到板边/开槽间距

新增全局 `minCopperToBoardEdgeMm` 和网络类别 `minBoardEdgeClearanceMm`。规则会检查正极性铜图元及已重建的负极性铜区，到 step profile 外边界和内孔/开槽边界的最小距离。完整 profile 存在时，即使未配置最小边距，也会检查铜区是否越出板框或落入开槽；启用最小边距但 profile 缺失时会产生覆盖警告，不会将该项默认为通过。圆形焊盘、走线和圆弧仍使用多边形离散近似；负极性层已对唯一归属 PLN 网络的铜连通区域应用网络类别板边间距；未归属区域只使用全局阈值（若配置）并产生覆盖警告。


### 钻孔、孔环与孔到铜间距

新增 `minAnnularRingMm` 与 `minDrillToCopperClearanceMm`。规则读取 ODB++ DRILL 图层、tools 文件中的 plated/nonplated 类型及 matrix 的 START_NAME/END_NAME 跨层范围。镀铜孔检查同心铜焊盘最小孔环，并对已解析网络的异网铜图元执行孔到铜间距；非镀铜孔检查跨层铜区，包括已重建的负极性铜区。未知钻孔类型、缺失工具尺寸、未归属网络和未重建负片会产生覆盖警告；BACKDRILL 的停止层与原始 Via 配对由独立规则检查，残桩长度仍需制造数据验证。直线槽/弧槽参与孔到铜、孔到孔及可匹配同网络焊盘时的局部孔环检查。


### 阻焊扩展

新增全局 `minSolderMaskExpansionMm` 和网络类别 `minSolderMaskExpansionMm`。检查使用铜焊盘与阻焊开窗的实际轮廓包含关系和边界距离，支持圆、椭圆胶囊、矩形/圆角矩形、八边形、Donut 及旋转/镜像轮廓；偏移、尺寸不足或形状不匹配时不判定通过。未找到同心开窗的焊盘会报告覆盖警告。阻焊桥宽度另由 `minSolderMaskSliverMm` 检查；负极性阻焊层仍保守跳过，非 pad 的阻焊扩展及异形偏心开窗尚有覆盖限制。


阻焊规则还新增 `minSolderMaskSliverMm`，通过阻焊开窗图元之间的最小边界距离检查阻焊桥宽度；负极性阻焊层会产生覆盖警告并跳过。

 
### 丝印到阻焊开窗间距

新增 `minSilkToMaskClearanceMm`，检查顶/底丝印几何到对应阻焊开窗的最小距离。解析器会保留原始 feature 序号和记录数；未支持的文本图元会触发覆盖警告，不会假装完成丝印检查。负极性丝印/阻焊层保守跳过。当前检查依赖已解析的 P/L/A/S 几何，文本轮廓、字体外形和复杂复合图元尚未完整解析。

 
网络类别中的 `minElectricalClearanceMm` 现在会参与异网铜间距阈值，并以独立规则名报告。它只执行用户配置的二维直线电气间隙值，不会根据工作电压自动推导标准要求；`minCreepageMm` 仍需后续结合板面路径、槽孔和材料信息实现，不能与直线间隙混为一谈。

 
新增 `minDrillToDrillClearanceMm`，按钻孔 START_NAME/END_NAME 的 Z 跨层范围是否重叠，检查不同钻孔之间的最小边到边距离；不相交的盲孔/埋孔跨层范围不会互相误报。同心的多工序孔按一个阶梯孔处理，不重复报告。

 
钻孔几何检查覆盖圆形 pad、直线槽和弧形槽；孔到孔按 Z 跨层范围重叠关系计算边界间距。镀铜槽孔的局部孔环通过 EDA `FID H` 与同网络铜焊盘几何匹配。镀铜槽孔现已进入跨层 Via 电气连接图；BACKDRILL 残桩长度仍未实现。

 
网络类别中的 `minCreepageMm` 已接入外层铜的保守爬电风险筛查：异网铜间欧氏直线距离是任何表面路径的下界；当该值低于配置要求时始终输出 `PCB-CREEPAGE-STRAIGHT-LINE-LOWER-BOUND` warning，不会因二维绕行估算较长而自动消除风险。若 step profile 完整，则以焊盘/走线/铺铜边界最近点为端点，计算受板框与内部槽孔约束的二维绕行路径估算，输出 `pathLengthMm` 和 `path` 折点坐标，仅供定位与复核。二维路径没有模拟槽壁/底面、其他铜障碍、阻焊/涂覆、材料组、污染等级和海拔，也不自动推导 IEC 绝缘限值；内部铜层不执行表面路径估算。独立 DRC Web 页面绘制路径缩略图并可展开查看坐标；ODB JSON 传递 `profileContours`、`profileGeometryIncomplete`、ODB layer `attributes`、带网络归属的 `copperComponents` 和 `edaDataWarnings`，确保 Web DRC 后端获得实际板框/槽孔、背钻属性、重建铜区及 EDA 覆盖告警。为限制复杂轮廓的最坏计算量，可见性图超过 128 个节点时跳过二维路径估算，但仍保留欧氏直线下界风险 warning，不会静默判定通过。

 
网络类别新增可选 `currentSizingModel: "IPC-2221"`。在同时配置设计电流、铜厚和允许温升时，系统会按外层/内层系数估算最小线宽，并与手工配置的最小线宽取较大值。该公式是 IPC-2221 经验曲线拟合，不是 IPC-2152 或热仿真；对高电流电源板只能作为初筛，仍需考虑邻近铜平面、板厚、散热、铜厚公差、过孔和实际电流分配。系数与公式参考 TI 设计指南和 KiCad PCB Calculator 文档。 

 
负极性层现在尝试利用 `SNT PLN` 中的 `FID L`，将 laminate 图元通过几何包含关系映射到重建后的铜连通区域。只有一个图元唯一命中一个铜区域时才赋网；多网命中会报冲突，未命中/多区域命中保持未归属。已归属区域开始参与同层网冲突、铜间距、电气间隙和爬电直线下界检查；未归属区域仍然跳过并给出覆盖警告。该映射需要真实 Altium ODB++ 样本进一步回归验证。


### IPC-2221 载流线宽估算

网络类别可选配置 `currentSizingModel: "IPC-2221"`，并提供 `designCurrentA`、`copperThicknessUm` 和 `maxTempRiseC`。估算关系为：

```
I = k × ΔT^0.44 × A^0.725
A = (I / (k × ΔT^0.44))^(1/0.725)
W = A / tCu
```

其中 A/W/tCu 使用 mil²/mil，外层 k=0.048、内层 k=0.024。系统将估算线宽与手工 `minTrackWidthMm` 取较大值。该经验公式的系数可参考 [TI TIDUCS7](https://www.ti.com/lit/ug/tiducs7/tiducs7.pdf) 和 [Renesas 电流测量设计指南](https://www.renesas.com/en/document/whp/sensing-elements-current-measurements)。该模型不考虑邻近平面、板厚、实际热边界和电流分流；高电流设计仍需按实际叠层和热条件复核。
启用该模型但缺少正数的设计电流、允许温升，或既没有有效默认铜厚也没有覆盖全部铜层的有效 `layerCopperThicknessUm` 时，系统会输出 `PCB-CURRENT-SIZING-CONFIG-INCOMPLETE`，不会静默地把手工线宽误当作公式计算结果；不支持的模型名称、非法图层铜厚覆盖及不存在的图层名也会分别产生配置 warning。

 
### BACKDRILL 意图与残桩覆盖

- 解析 `steps/<step>/layers/<layer>/attrlist` 中的层属性，识别 `.backdrill_penetrate_stop_layer`、`.drill_layer_direction` 和 `.backdrill_max_depth`。
- 对 `ADD_TYPE=BACKDRILL` 的钻孔层，检查 START_NAME/END_NAME 是否可映射到铜层、禁止穿透层是否存在且位于声明跨层范围内、钻孔方向/最大深度属性是否有效。
- 通过坐标容差将背钻孔与原始镀铜 Via 配对；未配对、缺少停止层或停止层越界会产生独立 warning。
- 已成功配对的背钻仍会产生 `PCB-BACKDRILL-RESIDUAL-STUB-UNVERIFIED` warning：当前不会仅凭层序推算残桩毫米数。精确残桩判定还需要可靠的物理叠层厚度、钻尖角度、深度公差、基准面和制造商实测数据。
### 镀铜槽孔跨层 Via 连通

- 镀铜直线槽/弧槽已进入 board-level Via 连接图；使用槽孔中心线与刀具半径形成的扫掠轮廓，检查其与各跨层铜图元/已重建铜连通分量的实际接触。
- 支持与焊盘、直线/圆弧走线、正极性铺铜面及已重建正/负极性铜连通分量建立层连接引用；网络归属来自各铜层的 EDA/net 数据，不以钻孔层 FID H 标签替代铜层网络。
- 多个铜层连接引用汇总后参与跨层网名冲突检查。未形成至少两个铜层引用，或铜层缺少唯一网名时，DRC 输出覆盖 warning。
- 几何仍基于离散圆弧/多边形近似；槽孔端部采用刀具半径扫掠，不代表制造商钻铣补偿、镀铜厚度或电镀可靠性分析。需要真实 Altium ODB++ 样本验证不同导出器的槽孔 FID H 及工具类型语义。

### 负片层跨层 Via 连通覆盖边界
 
负极性层的 PLN 网络归属已用于同层异网间距、冲突检查和板级 Via 桶壁接触匹配。只有钻孔中心位于铜区内，或铜区边界距离不大于钻孔半径加 0.01 mm 离散容差时，负片铜连通区域才会加入 Via 图；更大的 antipad 不会被误判为连接。负片几何未重建或仍有未唯一归属的铜区时，DRC 输出 `PCB-NEGATIVE-PLANE-VIA-CONNECTIVITY-PARTIAL` 覆盖 warning。

 
孔环检查现在基于焊盘真实轮廓（圆、椭圆胶囊、矩形/圆角矩形、八边形、Donut 内孔及旋转），按钻孔中心到最近铜边界的距离减去钻孔半径估算最小孔环；钻孔落在 Donut 中央开口或超出焊盘铜区时按 0 mm 处理。曲线轮廓仍为多边形近似。

 
阻焊扩展由“最小宽高差”升级为实际焊盘轮廓包含与边界距离检查：支持圆、椭圆胶囊、矩形/圆角矩形、八边形、Donut 及旋转/镜像轮廓。只有铜焊盘完整落在同心阻焊开窗内才计算最小边界扩展；开窗偏移、尺寸不足或形状不匹配时不会凭外接尺寸误判通过。曲线仍采用离散轮廓近似。

 
### 线槽/弧槽到铜间距
 
已增加直线槽与弧形槽的中心线—刀具半径几何检查，纳入正极性铜图元及已重建负极性铜区的钻孔到铜间距计算。镀铜槽孔仍需可解析的 EDA `FID H` 网络归属；未归属负片铜区和未知刀具类型会产生覆盖警告。

 
钻孔到钻孔间距现支持圆形钻孔、直线槽和弧形槽的组合几何；按两孔跨层 Z 范围是否重叠筛选，再计算实际边界间距。不同跨层范围不重叠的盲孔/埋孔仍不会互相误报；同 XY 的多工序圆孔按阶梯孔处理。

 
镀铜直线槽/弧槽现在也可按其中心线、刀具半径与同网络铜焊盘轮廓估算局部孔环宽度。若 FID H 网络缺失、同网络铜焊盘无法唯一定位、负片层未能形成可用的孔环轮廓，系统会输出覆盖 warning；曲线/焊盘轮廓仍为离散近似。

 
负极性层的板级 Via 连接现在尝试将 PLN 已归属铜连通区域与钻孔桶壁进行几何接触匹配：只有钻孔中心位于铜区内，或铜区内边界距离不大于钻孔半径加 0.01 mm 离散容差时，才将该负片区域加入 Via 连接；更大的 antipad 间隙不会被误认为电气连接。Via 连接记录可区分铜焊盘 feature 与负片铜连通 component。负片未归属区域仍通过 DRC 覆盖 warning 明示。

 
跨层电气连接图现同时纳入圆形镀铜孔和镀铜线槽/弧槽。槽孔以中心线与刀具半径扫掠轮廓匹配各铜层图元；未建立至少两个铜层引用或网络归属不完整时输出覆盖 warning。

 
对于明确标记为 PLATED/VIA 的圆形钻孔，若其跨越至少两个铜层但没有形成至少两个铜层连接引用，DRC 会报告 `PCB-VIA-CONNECTIVITY-INCOMPLETE`，避免因 Via 匹配失败而静默漏掉跨层连接检查。

 
IPC-2221 载流线宽规则支持网络类别内的 `layerCopperThicknessUm` 覆盖表，可为不同铜层配置不同铜厚；未配置的层回退到类别默认铜厚。


### ODB++ 热焊盘符号识别（几何覆盖仍在开发）
- 解析器识别 ODB++ 标准 round/square/rectangular/oval thermal 符号的已支持命名形式，保留外形尺寸、内径（适用时）、旋转角、辐条数量、gap 参数及部分 air-gap/line-width 参数。
- round thermal 的 `thr`（圆头辐条间隙）和 `ths`（方头辐条间隙）已按外径、内径、角度、辐条数量和 gap 参数离散重建为独立环形扇区；可参与 P/N 布尔合成和一般铜间距几何计算。圆弧弦高误差目标为 0.005 mm，圆头使用圆端线段缓冲近似。
- square `s_ths`、square-open `s_tho`、square-round `sr_ths` 已按外/内轮廓与径向 gap 切割重建为独立铜扇区；圆角方形、矩形和椭圆热焊盘仍会生成明确 warning 并从几何判定中排除，不再被静默降级成圆形焊盘。
- 当前尚未独立判定最小辐条宽度、辐条连通完整性或制造能力，也未验证所有 CAD 导出器对 thermal symbol 的极性使用方式；相关报告不能据此声称这些项目合格。


### ODB++ UNITS 与标准符号尺寸
- features 文件坐标现在按其 `UNITS=MM` / `UNITS=INCH` 转换；缺失指令时按 ODB++ 产品模型默认 imperial 处理。
- 标准符号尺寸默认遵循该 features 文件单位：MM 下为 micron，INCH 下为 mil；符号定义显式后缀 `M` / `I` 分别按 micron / mil 解释。
- 热焊盘参数解析区分圆形、方形、圆方形、矩形、椭圆和 oblong 家族，并保留圆角半径/角组合等附加参数。除已完成的 round `thr` / `ths` 外，其他热焊盘几何仍明确报告为 unsupported，不会误用圆形模型。


### 高电流网络的并联过孔载流检查（企业标定模型）

网络类别可配置：

- `viaCurrentCapacityA`：单个已验证镀铜通孔在指定企业工艺/板厚/孔径/孔铜厚度/温升条件下允许的连续载流能力，单位 A。
- `viaCurrentQualification`：企业温升试验/热仿真/工艺资格记录编号；必须填写，便于追溯容量依据。
- `viaCurrentMinDrillDiameterMm` / `viaCurrentMaxDrillDiameterMm`：该资格覆盖的成品钻孔直径范围；只有孔径在范围内的圆形镀铜 Via 才计入数量。
- `viaCurrentStartLayer` / `viaCurrentEndLayer`：该资格覆盖的铜层跨度；ODB++ Via 起止层必须与配置相同（允许反向），避免把不同板厚/盲埋孔跨度混用同一载流容量。
- `viaCurrentDeratingFactor`：额外降额系数，范围 `(0, 1]`；省略或设为 0 时按 1.0 处理。实际建议由企业结合温升测试、热仿真和电流分配裕量标定。
- `designCurrentA`：该网络类别的设计电流。系统按 `ceil(designCurrentA / (viaCurrentCapacityA × viaCurrentDeratingFactor))` 估算所需并联 Via 数量，并与 ODB++ Via 连接图中已确认的镀铜圆形Via 数量比较。

该检查只统计至少连接两个铜层、且能与钻孔层中镀铜圆形 pad hole 几何匹配的 Via。对完全没有识别到 Via 的网络，只有当其在配置的起止铜层上均有明确网络归属时，才报告 0 个 Via 的数量不足；仅出现在单一铜层的网络不会被强制要求设置 Via。ODB++ `eda/data` 中的网络名也会合并进设计网络清单，保证 Web JSON 往返后仍可识别 EDA-only 网络。网名缺失/冲突、钻孔几何未匹配时会输出覆盖警告，不会把未知 Via 计入可用数量。镀铜槽孔、盲埋孔特殊结构、不同孔径/板厚混合并联、过孔间电流分配、热耦合和焊盘/铜平面扩散效应仍需单独评估。

**重要边界：** `viaCurrentCapacityA` 是企业验证输入，不是系统按孔径自动计算出的 IPC 额定值；没有经过工艺/温升验证的容量不得用于设计放行。该数量检查也不证明每个 Via 实际均流或满足温升限制。
