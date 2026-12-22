// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {IERC20} from "@openzeppelin/contracts/token/ERC20/IERC20.sol";
import {SafeERC20} from "@openzeppelin/contracts/token/ERC20/utils/SafeERC20.sol";

/// @title BatchSweep —— 收单网关批量归集 / 批量加油合约
/// @notice 两级权限（td_v3 §12）：
///   owner（部署者，OZ Ownable）：
///     - setOperator：授权 / 撤销操作者
///     - setSweepTarget：变更归集地址（batchSweepToken 的唯一资金出口）
///     - transferOwnership / renounceOwnership（OZ 标准能力）
///   operator（白名单）：仅能调用批量归集（= 批量转账）与批量加油，
///     无法指定资金去向 —— 代币只能流向合约内登记的 sweepTarget。
contract BatchSweep is Ownable {
    using SafeERC20 for IERC20;

    uint256 public constant MAX_BATCH = 200;

    /// @notice 操作者白名单：可发起批量归集 / 批量加油
    mapping(address => bool) public operators;

    /// @notice 归集目标地址（热钱包资金的聚合出口，段1 归集的目的地）
    address public sweepTarget;

    /// @notice 已执行的归集批次：batchId 防重放（同一批不会重复归集）
    mapping(bytes32 => bool) public executedBatches;

    event OperatorUpdated(address indexed operator, bool allowed);
    event SweepTargetUpdated(address indexed previous, address indexed current);
    event BatchSwept(bytes32 indexed batchId, address indexed token, uint256 total, uint256 count, address indexed caller);
    event BatchFueled(uint256 total, uint256 count, address indexed caller);

    error NotOperator();
    error LengthMismatch();
    error EmptyBatch();
    error TooMany(uint256 count);
    error ValueMismatch();
    error ZeroAddress();
    error NativeTransferFailed(address to);
    error AlreadyExecuted(bytes32 batchId);

    /// @param initialOwner 合约所有者（网关治理方）
    /// @param sweepTarget_ 初始归集地址（归集钱包）
    constructor(address initialOwner, address sweepTarget_) Ownable(initialOwner) {
        if (sweepTarget_ == address(0)) revert ZeroAddress();
        sweepTarget = sweepTarget_;
    }

    modifier onlyOperator() {
        if (!operators[msg.sender]) revert NotOperator();
        _;
    }

    /// @notice owner：授权 / 撤销操作者
    function setOperator(address operator, bool allowed) external onlyOwner {
        if (operator == address(0)) revert ZeroAddress();
        operators[operator] = allowed;
        emit OperatorUpdated(operator, allowed);
    }

    /// @notice owner：变更归集地址（operator 无权触碰）
    function setSweepTarget(address target) external onlyOwner {
        if (target == address(0)) revert ZeroAddress();
        emit SweepTargetUpdated(sweepTarget, target);
        sweepTarget = target;
    }

    /// @notice operator：批量归集 ERC20（批量转账）。
    /// 各 from 必须预先 approve 本合约；资金只能流向 sweepTarget。
    /// batchId 幂等防重：同一批次重复提交 revert（链下以事件/该 mapping 判断是否已上链）。
    /// 金额为 0 的条目静默跳过（链下聚合任务可能出现空额）。
    /// @return total 实际归集总额
    function batchSweepToken(bytes32 batchId, address token, address[] calldata froms, uint256[] calldata amounts)
        external
        onlyOperator
        returns (uint256 total)
    {
        if (executedBatches[batchId]) revert AlreadyExecuted(batchId);
        if (froms.length != amounts.length) revert LengthMismatch();
        if (froms.length == 0) revert EmptyBatch();
        if (froms.length > MAX_BATCH) revert TooMany(froms.length);

        for (uint256 i = 0; i < froms.length; i++) {
            uint256 amount = amounts[i];
            if (amount == 0) continue;
            total += amount;
            SafeERC20.safeTransferFrom(IERC20(token), froms[i], sweepTarget, amount);
        }
        executedBatches[batchId] = true;
        emit BatchSwept(batchId, token, total, froms.length, msg.sender);
    }

    /// @notice operator：批量加油（给收款地址补原生币，用于支付 approve / 直转的 gas）。
    /// msg.value 必须等于 Σamounts，资金即时转发、不留存合约。
    function batchFuelNative(address payable[] calldata tos, uint256[] calldata amounts)
        external
        payable
        onlyOperator
    {
        if (tos.length != amounts.length) revert LengthMismatch();
        if (tos.length == 0) revert EmptyBatch();
        if (tos.length > MAX_BATCH) revert TooMany(tos.length);

        uint256 sum;
        for (uint256 i = 0; i < tos.length; i++) sum += amounts[i];
        if (msg.value != sum) revert ValueMismatch();

        for (uint256 i = 0; i < tos.length; i++) {
            (bool ok,) = tos[i].call{value: amounts[i]}("");
            if (!ok) revert NativeTransferFailed(tos[i]);
        }
        emit BatchFueled(sum, tos.length, msg.sender);
    }

    /// @notice 允许合约兜底接收原生币（误转抢救通道，业务上不使用）
    receive() external payable {}
}
